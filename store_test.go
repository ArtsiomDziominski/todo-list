package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ---------- помощники ----------

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tracker.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	clock := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)
	s.setNow(func() time.Time { clock = clock.Add(time.Minute); return clock })
	return s, path
}

type result[T any] struct {
	v   T
	err error
}

func res[T any](v T, err error) result[T] { return result[T]{v, err} }

func (r result[T]) get(t *testing.T) T {
	t.Helper()
	if r.err != nil {
		t.Fatal(r.err)
	}
	return r.v
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func youtube(t *testing.T, s *Store) Label {
	t.Helper()
	for _, tpl := range s.Snapshot().Labels {
		if tpl.Name == "YouTube-видео" {
			return tpl
		}
	}
	t.Fatal("нет стартового шаблона «YouTube-видео»")
	return Label{}
}

func countDone(task Task) (done, total int) {
	for _, st := range task.Stages {
		for _, it := range st.Items {
			total++
			if it.Done {
				done++
			}
		}
	}
	for _, it := range task.Checklist {
		total++
		if it.Done {
			done++
		}
	}
	return
}

func openOK(t *testing.T, path string) *Store {
	t.Helper()
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func simpleLabel(t *testing.T, s *Store) Label {
	t.Helper()
	for _, l := range s.Snapshot().Labels {
		if l.Name == "Простые задачи" {
			return l
		}
	}
	t.Fatal("нет стартовой метки «Простые задачи»")
	return Label{}
}

func findTask(t *testing.T, s *Store, id string) Task {
	t.Helper()
	d := s.Snapshot()
	task, _, err := d.task(id)
	if err != nil {
		t.Fatalf("задача %s: %v", id, err)
	}
	return *task
}

// ---------- стартовые данные ----------

func TestSeed(t *testing.T) {
	s, path := newTestStore(t)
	tpl := youtube(t, s)
	want := []string{"Тема", "Сценарий", "Озвучка", "Раскадровка", "Монтаж", "Упаковка", "Публикация"}
	if len(tpl.Stages) != len(want) {
		t.Fatalf("стадий %d, ожидалось %d", len(tpl.Stages), len(want))
	}
	total := 0
	for i, st := range tpl.Stages {
		if st.Name != want[i] {
			t.Errorf("стадия %d: %q, ожидалось %q", i+1, st.Name, want[i])
		}
		total += len(st.Items)
	}
	if total != 24 {
		t.Errorf("всего пунктов %d, ожидалось 24", total)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("файл данных не создан сразу: %v", err)
	}
	// повторное открытие не пересоздаёт шаблон с новыми ID
	again := openOK(t, path)
	if again.Snapshot().Labels[0].ID != tpl.ID || len(again.Snapshot().Labels) != 2 {
		t.Error("после перезапуска у шаблона другой ID")
	}
}

// ---------- сценарий 1: полный цикл видео и следующая задача ----------

func TestScenario1_FullCycleAndNextTask(t *testing.T) {
	s, path := newTestStore(t)
	proj := res(s.CreateProject("Канал про историю")).get(t)
	tpl := youtube(t, s)

	task := res(s.CreateTask(TaskInput{
		ProjectID: proj.ID, LabelID: tpl.ID, Title: "Видео #1", Deadline: "2026-12-20",
	})).get(t)
	if task.Status != StatusTodo || task.StartedAt != nil {
		t.Fatalf("новая задача должна быть «не начата»: %+v", task)
	}
	if len(task.Stages) != 7 || task.Stages[0].SourceID != tpl.Stages[0].ID {
		t.Fatalf("стадии не скопированы из шаблона: %+v", task.Stages)
	}

	task = res(s.StartTask(task.ID)).get(t)
	if task.Status != StatusInProgress || task.CurrentStage != 0 || task.StartedAt == nil {
		t.Fatalf("после «взять в работу» ожидалась первая стадия: %+v", task)
	}

	for i := range task.Stages {
		for _, it := range task.Stages[i].Items {
			task = res(s.SetItemDone(task.ID, task.Stages[i].ID, it.ID, true)).get(t)
		}
		if i < len(task.Stages)-1 {
			task = res(s.NextStage(task.ID)).get(t)
			if task.CurrentStage != i+1 {
				t.Fatalf("после NextStage стадия %d, ожидалась %d", task.CurrentStage, i+1)
			}
		}
	}
	if _, err := s.NextStage(task.ID); err == nil {
		t.Error("с последней стадии дальше идти нельзя")
	}
	if d, n := countDone(task); d != n || n != 24 {
		t.Fatalf("отмечено %d из %d", d, n)
	}

	task = res(s.CompleteTask(task.ID)).get(t)
	if task.Status != StatusDone || task.CompletedAt == nil {
		t.Fatalf("задача не завершена: %+v", task)
	}
	if n := len(s.Snapshot().Tasks); n != 1 {
		t.Fatalf("после завершения автоматически ничего не создаётся, а задач %d", n)
	}

	next := res(s.CreateNextTask(task.ID, "Видео #2", "2027-01-10")).get(t)
	if next.Status != StatusTodo || next.ProjectID != proj.ID || next.LabelID != tpl.ID {
		t.Fatalf("следующая задача: %+v", next)
	}
	if next.Title != "Видео #2" || next.Deadline != "2027-01-10" {
		t.Fatalf("название/дедлайн следующей задачи: %q %q", next.Title, next.Deadline)
	}
	if d, n := countDone(next); d != 0 || n != 24 {
		t.Fatalf("у следующей задачи должны быть чистые чекбоксы: %d из %d", d, n)
	}

	// всё пережило перезапуск
	reopened := openOK(t, path)
	if got := len(reopened.Snapshot().Tasks); got != 2 {
		t.Fatalf("после перезапуска задач %d, ожидалось 2", got)
	}
}

// ---------- сценарий 2: завершить и отказаться от следующей ----------

func TestScenario2_CompleteWithoutNext(t *testing.T) {
	s, _ := newTestStore(t)
	proj := res(s.CreateProject("П")).get(t)
	task := res(s.CreateTask(TaskInput{ProjectID: proj.ID, LabelID: youtube(t, s).ID, Title: "Видео"})).get(t)
	res(s.StartTask(task.ID)).get(t)
	res(s.CompleteTask(task.ID)).get(t)
	// «нет» — интерфейс просто ничего не вызывает
	if n := len(s.Snapshot().Tasks); n != 1 {
		t.Fatalf("задач %d, ожидалась 1", n)
	}
	// и задачу можно завершить с неотмеченными пунктами (только предупреждение в UI)
	if got := findTask(t, s, task.ID); got.Status != StatusDone {
		t.Fatal("задача не завершена")
	}
}

// ---------- сценарий 3: дедлайн в прошлом ----------
// Просроченность считает интерфейс (по локальной дате); здесь проверяем,
// что дедлайн в прошлом можно поставить и поменять у задачи в любом статусе.

func TestScenario3_DeadlineAnyTime(t *testing.T) {
	s, _ := newTestStore(t)
	proj := res(s.CreateProject("П")).get(t)
	task := res(s.CreateTask(TaskInput{ProjectID: proj.ID, LabelID: simpleLabel(t, s).ID, Title: "Простая", Deadline: "2027-01-01"})).get(t)
	task = res(s.UpdateTaskInfo(task.ID, TaskInfo{ProjectID: proj.ID, Title: task.Title, Deadline: "2026-12-01"})).get(t)
	if task.Deadline != "2026-12-01" {
		t.Fatalf("дедлайн не изменился: %q", task.Deadline)
	}
	res(s.CompleteTask(task.ID)).get(t)
	task = res(s.UpdateTaskInfo(task.ID, TaskInfo{ProjectID: proj.ID, Title: task.Title, Deadline: ""})).get(t)
	if task.Deadline != "" {
		t.Fatal("дедлайн у завершённой задачи должен меняться/сниматься")
	}
	if _, err := s.UpdateTaskInfo(task.ID, TaskInfo{ProjectID: proj.ID, Title: "x", Deadline: "01.12.2026"}); err == nil {
		t.Error("дата в неверном формате должна отклоняться")
	}
}

// ---------- сценарий 4: изменение шаблона не трогает задачи ----------

func TestScenario4_LabelEditDoesNotTouchTasks(t *testing.T) {
	s, _ := newTestStore(t)
	proj := res(s.CreateProject("П")).get(t)
	tpl := youtube(t, s)
	task := res(s.CreateTask(TaskInput{ProjectID: proj.ID, LabelID: tpl.ID, Title: "Видео"})).get(t)
	before := findTask(t, s, task.ID)

	edited := tpl
	edited.Stages = append([]LabelStage{}, tpl.Stages...)
	edited.Stages[0] = LabelStage{ID: tpl.Stages[0].ID, Name: "Идея", Items: []StageItem{{Text: "Новый пункт"}}}
	edited.Stages = edited.Stages[:len(edited.Stages)-1]                    // удалили «Публикация»
	edited.Stages[1], edited.Stages[2] = edited.Stages[2], edited.Stages[1] // переставили
	edited.Stages = append(edited.Stages, LabelStage{Name: "Аналитика", Items: []StageItem{{Text: "Посмотреть статистику"}}})
	saved := res(s.SaveLabel(edited)).get(t)

	if saved.Stages[0].Name != "Идея" || saved.Stages[0].Items[0].ID == "" || saved.Stages[len(saved.Stages)-1].ID == "" {
		t.Fatalf("шаблон сохранён неправильно: %+v", saved.Stages)
	}

	after := findTask(t, s, task.ID)
	if len(after.Stages) != len(before.Stages) {
		t.Fatalf("у задачи изменилось число стадий: %d → %d", len(before.Stages), len(after.Stages))
	}
	for i := range before.Stages {
		if after.Stages[i].Name != before.Stages[i].Name || len(after.Stages[i].Items) != len(before.Stages[i].Items) {
			t.Errorf("стадия %d задачи изменилась: %+v → %+v", i, before.Stages[i], after.Stages[i])
		}
	}

	// новая задача берёт новую версию шаблона
	fresh := res(s.CreateTask(TaskInput{ProjectID: proj.ID, LabelID: tpl.ID, Title: "Видео 2"})).get(t)
	if fresh.Stages[0].Name != "Идея" || len(fresh.Stages) != len(saved.Stages) {
		t.Errorf("новая задача должна получить новую версию шаблона: %+v", fresh.Stages)
	}

	// пункт, добавленный/убранный в задаче, не меняет шаблон
	stage := after.Stages[0]
	res(s.AddItem(task.ID, stage.ID, "Только для этой задачи")).get(t)
	res(s.RemoveItem(task.ID, stage.ID, stage.Items[0].ID)).get(t)
	if got := youtube(t, s); len(got.Stages[0].Items) != 1 || got.Stages[0].Items[0].Text != "Новый пункт" {
		t.Errorf("правка задачи изменила шаблон: %+v", got.Stages[0])
	}
}

// ---------- сценарий 5: простая задача ----------

func TestScenario5_SimpleTask(t *testing.T) {
	s, _ := newTestStore(t)
	proj := res(s.CreateProject("Дом")).get(t)
	task := res(s.CreateTask(TaskInput{ProjectID: proj.ID, LabelID: simpleLabel(t, s).ID, Title: "Купить микрофон"})).get(t)
	if task.LabelID != simpleLabel(t, s).ID || len(task.Stages) != 0 || task.Status != StatusTodo {
		t.Fatalf("простая задача: %+v", task)
	}
	task = res(s.AddItem(task.ID, "", "Сравнить модели")).get(t)
	task = res(s.AddItem(task.ID, "", "Заказать")).get(t)
	task = res(s.StartTask(task.ID)).get(t)
	for _, it := range task.Checklist {
		task = res(s.SetItemDone(task.ID, "", it.ID, true)).get(t)
	}
	if _, err := s.NextStage(task.ID); err == nil {
		t.Error("у простой задачи нет стадий")
	}
	task = res(s.CompleteTask(task.ID)).get(t)
	if task.Status != StatusDone {
		t.Fatal("не завершена")
	}
	if _, err := s.CreateNextTask(task.ID, "x", ""); err == nil {
		t.Error("для простой задачи следующая задача не создаётся")
	}
}

// ---------- доска и переходы ----------

func TestBoardMoves(t *testing.T) {
	s, _ := newTestStore(t)
	proj := res(s.CreateProject("П")).get(t)
	task := res(s.CreateTask(TaskInput{ProjectID: proj.ID, LabelID: youtube(t, s).ID, Title: "В"})).get(t)

	if _, err := s.NextStage(task.ID); err == nil {
		t.Error("у не начатой задачи стадию двигать нельзя")
	}
	task = res(s.SetStage(task.ID, 3)).get(t) // перетащили из «Не начата» в «Раскадровку»
	if task.Status != StatusInProgress || task.CurrentStage != 3 || task.StartedAt == nil {
		t.Fatalf("SetStage из «не начата»: %+v", task)
	}
	task = res(s.PrevStage(task.ID)).get(t)
	if task.CurrentStage != 2 {
		t.Fatalf("PrevStage: %d", task.CurrentStage)
	}
	if _, err := s.SetStage(task.ID, 7); err == nil {
		t.Error("стадии 8 нет")
	}
	task = res(s.CompleteTask(task.ID)).get(t)
	task = res(s.SetStage(task.ID, 6)).get(t) // из «Готово» обратно в стадию
	if task.Status != StatusInProgress || task.CompletedAt != nil {
		t.Fatalf("SetStage из «готово»: %+v", task)
	}
	task = res(s.ResetTask(task.ID)).get(t)
	if task.Status != StatusTodo || task.StartedAt != nil || task.CurrentStage != 0 {
		t.Fatalf("ResetTask: %+v", task)
	}
	res(s.CompleteTask(task.ID)).get(t)
	task = res(s.ReopenTask(task.ID)).get(t)
	if task.Status != StatusInProgress || task.StartedAt == nil {
		t.Fatalf("ReopenTask: %+v", task)
	}
}

// ---------- проекты и шаблоны ----------

func TestProjects(t *testing.T) {
	s, _ := newTestStore(t)
	p := res(s.CreateProject("Канал")).get(t)
	if _, err := s.CreateProject("канал"); err == nil {
		t.Error("дубликат имени проекта")
	}
	res(s.RenameProject(p.ID, "Канал 2")).get(t)
	task := res(s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: simpleLabel(t, s).ID, Title: "x"})).get(t)
	if err := s.DeleteProject(p.ID); err == nil || !strings.Contains(err.Error(), "задачи") {
		t.Errorf("проект с задачами удалять нельзя: %v", err)
	}
	noErr(t, s.DeleteTask(task.ID))
	noErr(t, s.DeleteProject(p.ID))
	if _, err := s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: simpleLabel(t, s).ID, Title: "x"}); err == nil {
		t.Error("задача в несуществующем проекте")
	}
}

func TestLabelDeleteArchivesWhenUsed(t *testing.T) {
	s, _ := newTestStore(t)
	p := res(s.CreateProject("П")).get(t)
	tpl := youtube(t, s)
	task := res(s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: tpl.ID, Title: "x"})).get(t)

	archived := res(s.DeleteLabel(tpl.ID)).get(t)
	if !archived {
		t.Fatal("используемый шаблон должен уйти в архив")
	}
	if _, err := s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: tpl.ID, Title: "y"}); err == nil {
		t.Error("по архивному шаблону новые задачи не создаются")
	}
	res(s.StartTask(task.ID)).get(t) // старая задача работает
	noErr(t, s.RestoreLabel(tpl.ID))
	res(s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: tpl.ID, Title: "y"})).get(t)

	empty := res(s.CreateLabel("Shorts", "")).get(t)
	if len(empty.Stages) != 0 || empty.Color == "" {
		t.Fatalf("новая метка — без стадий и с цветом: %+v", empty)
	}
	if archived := res(s.DeleteLabel(empty.ID)).get(t); archived {
		t.Error("неиспользуемый шаблон удаляется полностью")
	}
	if _, err := s.SaveLabel(Label{ID: tpl.ID, Name: "", Stages: nil}); err == nil {
		t.Error("метку без названия сохранять нельзя")
	}
	dup := res(s.DuplicateLabel(tpl.ID)).get(t)
	if dup.ID == tpl.ID || dup.Stages[0].ID == tpl.Stages[0].ID || len(dup.Stages) != len(tpl.Stages) {
		t.Errorf("копия шаблона: %+v", dup)
	}
}

func TestBrokenFileIsBackedUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.json")
	if err := os.WriteFile(path, []byte("{не json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := openOK(t, path)
	if len(s.Snapshot().Labels) != 2 {
		t.Error("после повреждённого файла должны быть стартовые данные")
	}
	if m, _ := filepath.Glob(path + ".broken-*"); len(m) != 1 {
		t.Fatalf("резервная копия: %v", m)
	}
}

// ---------- «создать такую же» ----------

func TestCreateTaskFrom(t *testing.T) {
	s, _ := newTestStore(t)
	p1 := res(s.CreateProject("Блог")).get(t)
	p2 := res(s.CreateProject("Работа")).get(t)
	tpl := youtube(t, s)

	src := res(s.CreateTask(TaskInput{ProjectID: p1.ID, LabelID: tpl.ID, Title: "Выпуск 7", Description: "заметки", Deadline: "2026-12-20"})).get(t)
	stage := src.Stages[0]
	res(s.AddItem(src.ID, stage.ID, "Свой пункт")).get(t)
	res(s.SetItemDone(src.ID, stage.ID, stage.Items[0].ID, true)).get(t)
	res(s.CompleteTask(src.ID)).get(t)

	// по умолчанию — текущая версия шаблона, поля из формы
	a := res(s.CreateTaskFrom(src.ID, CopyInput{ProjectID: p2.ID, Title: "Выпуск 8", Description: "новое", Deadline: "2027-01-05"})).get(t)
	if a.LabelID != tpl.ID || a.ProjectID != p2.ID || a.Title != "Выпуск 8" || a.Description != "новое" || a.Deadline != "2027-01-05" || a.Status != StatusTodo {
		t.Fatalf("копия по шаблону: %+v", a)
	}
	if n := len(a.Stages[0].Items); n != 3 {
		t.Errorf("без CopyItems пункты берутся из шаблона (3), получено %d", n)
	}

	// CopyItems — пункты исходной задачи, включая добавленный вручную, без отметок
	b := res(s.CreateTaskFrom(src.ID, CopyInput{ProjectID: p1.ID, Title: "Выпуск 8", CopyItems: true})).get(t)
	if n := len(b.Stages[0].Items); n != 4 || b.Stages[0].Items[3].Text != "Свой пункт" {
		t.Errorf("с CopyItems ожидалось 4 пункта со «Свой пункт»: %+v", b.Stages[0].Items)
	}
	if d, _ := countDone(b); d != 0 {
		t.Errorf("отметки должны быть сброшены, отмечено %d", d)
	}
	if b.Stages[0].ID == src.Stages[0].ID || b.Stages[0].SourceID != src.Stages[0].SourceID {
		t.Error("у копии новые ID стадий, но та же связь с шаблоном")
	}

	// простая задача: чек-лист копируется по флагу
	simple := res(s.CreateTask(TaskInput{ProjectID: p1.ID, LabelID: simpleLabel(t, s).ID, Title: "Бэкап"})).get(t)
	simple = res(s.AddItem(simple.ID, "", "Скопировать фото")).get(t)
	res(s.SetItemDone(simple.ID, "", simple.Checklist[0].ID, true)).get(t)
	c := res(s.CreateTaskFrom(simple.ID, CopyInput{ProjectID: p1.ID, Title: "Бэкап", CopyItems: true})).get(t)
	if c.LabelID != simpleLabel(t, s).ID || len(c.Checklist) != 1 || c.Checklist[0].Done {
		t.Errorf("копия простой задачи: %+v", c)
	}
	if _, err := s.CreateTaskFrom(simple.ID, CopyInput{ProjectID: p1.ID, Title: " "}); err == nil {
		t.Error("пустое название должно отклоняться")
	}
}

// ---------- метка без стадий ----------

func TestLabelWithoutStagesThenWithStages(t *testing.T) {
	s, _ := newTestStore(t)
	p := res(s.CreateProject("Дом")).get(t)
	lbl := res(s.CreateLabel("Ремонт", "#123ABC")).get(t)
	if lbl.Color != "#123abc" {
		t.Errorf("цвет: %q", lbl.Color)
	}
	old := res(s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: lbl.ID, Title: "Покрасить стены"})).get(t)
	if len(old.Stages) != 0 {
		t.Fatal("с меткой без стадий задача простая")
	}

	lbl.Stages = []LabelStage{{Name: "Закупка", Items: []StageItem{{Text: "Краска"}}}, {Name: "Работа"}}
	res(s.SaveLabel(lbl)).get(t)

	fresh := res(s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: lbl.ID, Title: "Пол"})).get(t)
	if len(fresh.Stages) != 2 || fresh.Stages[0].Items[0].Text != "Краска" {
		t.Errorf("новая задача должна получить стадии метки: %+v", fresh.Stages)
	}
	if got := findTask(t, s, old.ID); len(got.Stages) != 0 {
		t.Error("старая задача не должна меняться при правке метки")
	}
	if _, err := s.CreateTask(TaskInput{ProjectID: p.ID, Title: "без метки"}); err == nil {
		t.Error("метка обязательна")
	}
}

func TestMigrateV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.json")
	v1 := `{"version":1,"projects":[{"id":"p1","name":"Канал"}],
"templates":[{"id":"t1","name":"YouTube-видео","stages":[{"id":"s1","name":"Тема","items":[{"id":"i1","text":"Выбрать"}]}],"archived":false}],
"tasks":[
 {"id":"a","projectId":"p1","templateId":"t1","title":"Видео","status":"in_progress","currentStage":0,
  "stages":[{"id":"x","sourceId":"s1","name":"Тема","items":[{"id":"y","text":"Выбрать","done":true}]}],"checklist":[],"createdAt":"2026-12-01T10:00:00Z"},
 {"id":"b","projectId":"p1","templateId":"","title":"Купить","status":"todo","stages":[],
  "checklist":[{"id":"c","text":"Микрофон","done":false}],"createdAt":"2026-12-01T10:00:00Z"}]}`
	if err := os.WriteFile(path, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	s := res(OpenStore(path)).get(t)
	d := s.Snapshot()
	if d.Version != dataVersion || len(d.Labels) != 2 || d.Labels[0].ID != "t1" || len(d.Labels[0].Stages) != 1 {
		t.Fatalf("метки после миграции: %+v", d.Labels)
	}
	if d.Tasks[0].LabelID != "t1" || !d.Tasks[0].Stages[0].Items[0].Done {
		t.Errorf("задача по шаблону: %+v", d.Tasks[0])
	}
	if d.Tasks[1].LabelID != d.Labels[1].ID || d.Labels[1].Name != "Простые задачи" || len(d.Tasks[1].Checklist) != 1 {
		t.Errorf("простая задача: %+v", d.Tasks[1])
	}
	// файл уже перезаписан в новом формате
	again := res(OpenStore(path)).get(t)
	if again.Snapshot().Tasks[1].LabelID != d.Labels[1].ID {
		t.Error("после повторного открытия метка потерялась")
	}
}
