package main

import (
	"errors"
	"fmt"
	"time"
)

// ---------- создание и редактирование ----------

// CreateTask создаёт задачу в статусе «не начата» с выбранной меткой.
// Если у метки есть стадии — копирует их с пунктами (все не отмечены),
// иначе задача простая.
func (s *Store) CreateTask(in TaskInput) (Task, error) {
	var out Task
	err := s.mutate(func(d *Data) error {
		t, err := s.newTask(d, in)
		if err != nil {
			return err
		}
		d.Tasks = append(d.Tasks, t)
		out = t
		return nil
	})
	return out, err
}

// CreateNextTask — ответ «да» на вопрос «Создать следующую задачу по этому
// шаблону?» в самом простом виде: тот же проект и метка, свежая копия
// стадий из текущей версии метки, статус «не начата».
func (s *Store) CreateNextTask(fromID, title, deadline string) (Task, error) {
	var out Task
	err := s.mutate(func(d *Data) error {
		from, _, err := d.task(fromID)
		if err != nil {
			return err
		}
		if !from.hasStages() {
			return errors.New("следующую задачу по шаблону можно создать только для задачи со стадиями")
		}
		if from.Status != StatusDone {
			return errors.New("сначала завершите задачу")
		}
		t, err := s.newTask(d, TaskInput{ProjectID: from.ProjectID, LabelID: from.LabelID, Title: title, Deadline: deadline})
		if err != nil {
			return err
		}
		d.Tasks = append(d.Tasks, t)
		out = t
		return nil
	})
	return out, err
}

// CreateTaskFrom создаёт «такую же» задачу: поля — из формы (их можно было
// поправить), метка по умолчанию та же. Статус «не начата», отметки сброшены.
func (s *Store) CreateTaskFrom(fromID string, in CopyInput) (Task, error) {
	var out Task
	err := s.mutate(func(d *Data) error {
		from, _, err := d.task(fromID)
		if err != nil {
			return err
		}
		labelID := in.LabelID
		if labelID == "" {
			labelID = from.LabelID
		}
		if in.CopyItems && from.hasStages() && labelID != from.LabelID {
			return errors.New("чтобы скопировать стадии этой задачи, оставьте ту же метку")
		}
		t, err := s.newTask(d, TaskInput{
			ProjectID:   in.ProjectID,
			LabelID:     labelID,
			Title:       in.Title,
			Description: in.Description,
			Deadline:    in.Deadline,
		})
		if err != nil {
			return err
		}
		if in.CopyItems {
			if from.hasStages() {
				t.Stages, t.Checklist = copyTaskStages(from.Stages), []ChecklistItem{}
			} else if !t.hasStages() {
				t.Checklist = freshItems(from.Checklist)
			}
		}
		d.Tasks = append(d.Tasks, t)
		out = t
		return nil
	})
	return out, err
}

func copyTaskStages(src []TaskStage) []TaskStage {
	out := make([]TaskStage, 0, len(src))
	for _, st := range src {
		out = append(out, TaskStage{ID: newID(), SourceID: st.SourceID, Name: st.Name, Items: freshItems(st.Items)})
	}
	return out
}

func freshItems(src []ChecklistItem) []ChecklistItem {
	out := make([]ChecklistItem, 0, len(src))
	for _, it := range src {
		out = append(out, ChecklistItem{ID: newID(), Text: it.Text})
	}
	return out
}

func (s *Store) newTask(d *Data, in TaskInput) (Task, error) {
	title, err := cleanText(in.Title, "название задачи", maxTitleLen, true)
	if err != nil {
		return Task{}, err
	}
	desc, err := cleanText(in.Description, "описание", maxDescription, false)
	if err != nil {
		return Task{}, err
	}
	deadline, err := cleanDeadline(in.Deadline)
	if err != nil {
		return Task{}, err
	}
	if _, _, err := d.project(in.ProjectID); err != nil {
		return Task{}, err
	}
	if in.LabelID == "" {
		return Task{}, errors.New("выберите метку задачи")
	}
	lbl, _, err := d.label(in.LabelID)
	if err != nil {
		return Task{}, err
	}
	if lbl.Archived {
		return Task{}, fmt.Errorf("метка «%s» в архиве — верните её из архива, чтобы создавать задачи", lbl.Name)
	}

	return Task{
		ID:          newID(),
		ProjectID:   in.ProjectID,
		LabelID:     lbl.ID,
		Title:       title,
		Description: desc,
		Deadline:    deadline,
		Status:      StatusTodo,
		Stages:      copyStages(lbl.Stages),
		Checklist:   []ChecklistItem{},
		CreatedAt:   s.now(),
	}, nil
}

func copyStages(src []LabelStage) []TaskStage {
	out := make([]TaskStage, 0, len(src))
	for _, st := range src {
		ts := TaskStage{ID: newID(), SourceID: st.ID, Name: st.Name, Items: make([]ChecklistItem, 0, len(st.Items))}
		for _, it := range st.Items {
			ts.Items = append(ts.Items, ChecklistItem{ID: newID(), Text: it.Text})
		}
		out = append(out, ts)
	}
	return out
}

// UpdateTaskInfo меняет название, проект, описание и дедлайн — в любом статусе.
func (s *Store) UpdateTaskInfo(id string, in TaskInfo) (Task, error) {
	title, err := cleanText(in.Title, "название задачи", maxTitleLen, true)
	if err != nil {
		return Task{}, err
	}
	desc, err := cleanText(in.Description, "описание", maxDescription, false)
	if err != nil {
		return Task{}, err
	}
	deadline, err := cleanDeadline(in.Deadline)
	if err != nil {
		return Task{}, err
	}
	return s.updateTask(id, func(d *Data, t *Task) error {
		if _, _, err := d.project(in.ProjectID); err != nil {
			return err
		}
		t.ProjectID, t.Title, t.Description, t.Deadline = in.ProjectID, title, desc, deadline
		return nil
	})
}

func (s *Store) DeleteTask(id string) error {
	return s.mutate(func(d *Data) error {
		_, i, err := d.task(id)
		if err != nil {
			return err
		}
		d.Tasks = append(d.Tasks[:i], d.Tasks[i+1:]...)
		return nil
	})
}

// updateTask — общий каркас для операций над одной задачей.
func (s *Store) updateTask(id string, fn func(d *Data, t *Task) error) (Task, error) {
	var out Task
	err := s.mutate(func(d *Data) error {
		t, _, err := d.task(id)
		if err != nil {
			return err
		}
		if err := fn(d, t); err != nil {
			return err
		}
		out = *t
		return nil
	})
	return out, err
}

// ---------- статусы и стадии ----------

// StartTask — «взять в работу»: не начата → в работе, задача со стадиями
// встаёт на первую стадию.
func (s *Store) StartTask(id string) (Task, error) {
	return s.updateTask(id, func(_ *Data, t *Task) error {
		if t.Status != StatusTodo {
			return errors.New("задача уже в работе или завершена")
		}
		s.markStarted(t)
		t.CurrentStage = 0
		return nil
	})
}

func (s *Store) NextStage(id string) (Task, error) {
	return s.updateTask(id, func(_ *Data, t *Task) error {
		if err := requireStageWork(t); err != nil {
			return err
		}
		if t.CurrentStage >= len(t.Stages)-1 {
			return errors.New("это последняя стадия — задачу можно завершить")
		}
		t.CurrentStage++
		return nil
	})
}

func (s *Store) PrevStage(id string) (Task, error) {
	return s.updateTask(id, func(_ *Data, t *Task) error {
		if err := requireStageWork(t); err != nil {
			return err
		}
		if t.CurrentStage == 0 {
			return errors.New("это первая стадия")
		}
		t.CurrentStage--
		return nil
	})
}

// SetStage ставит задачу со стадиями на стадию index (перенос на доске).
// Не начатая задача при этом берётся в работу, завершённая — открывается снова.
func (s *Store) SetStage(id string, index int) (Task, error) {
	return s.updateTask(id, func(_ *Data, t *Task) error {
		if !t.hasStages() {
			return errors.New("у простой задачи нет стадий")
		}
		if index < 0 || index >= len(t.Stages) {
			return fmt.Errorf("нет стадии с номером %d", index+1)
		}
		switch t.Status {
		case StatusTodo:
			s.markStarted(t)
		case StatusDone:
			t.Status, t.CompletedAt = StatusInProgress, nil
		}
		t.CurrentStage = index
		return nil
	})
}

// CompleteTask — «завершить». Вопрос о следующей задаче задаёт интерфейс;
// здесь ничего автоматически не создаётся.
func (s *Store) CompleteTask(id string) (Task, error) {
	return s.updateTask(id, func(_ *Data, t *Task) error {
		if t.Status == StatusDone {
			return errors.New("задача уже завершена")
		}
		now := s.now()
		t.Status, t.CompletedAt = StatusDone, &now
		return nil
	})
}

// ReopenTask — завершена → в работе (стадия сохраняется).
func (s *Store) ReopenTask(id string) (Task, error) {
	return s.updateTask(id, func(_ *Data, t *Task) error {
		if t.Status != StatusDone {
			return errors.New("задача не завершена")
		}
		t.Status, t.CompletedAt = StatusInProgress, nil
		if t.StartedAt == nil {
			now := s.now()
			t.StartedAt = &now
		}
		return nil
	})
}

// ResetTask — вернуть в «не начата» (перенос в первую колонку доски).
// Отметки чекбоксов сохраняются.
func (s *Store) ResetTask(id string) (Task, error) {
	return s.updateTask(id, func(_ *Data, t *Task) error {
		t.Status, t.StartedAt, t.CompletedAt, t.CurrentStage = StatusTodo, nil, nil, 0
		return nil
	})
}

func (s *Store) markStarted(t *Task) {
	now := s.now()
	t.Status, t.StartedAt, t.CompletedAt = StatusInProgress, &now, nil
}

func requireStageWork(t *Task) error {
	if !t.hasStages() {
		return errors.New("у простой задачи нет стадий")
	}
	if t.Status != StatusInProgress {
		return errors.New("стадию можно менять только у задачи в работе")
	}
	return nil
}

// ---------- чек-листы ----------

// items возвращает чек-лист: стадии stageID у задачи по шаблону
// или собственный чек-лист простой задачи (stageID == "").
func items(t *Task, stageID string) (*[]ChecklistItem, error) {
	if !t.hasStages() {
		if stageID != "" {
			return nil, errors.New("у простой задачи нет стадий")
		}
		return &t.Checklist, nil
	}
	for i := range t.Stages {
		if t.Stages[i].ID == stageID {
			return &t.Stages[i].Items, nil
		}
	}
	return nil, errors.New("стадия не найдена")
}

func (s *Store) SetItemDone(taskID, stageID, itemID string, done bool) (Task, error) {
	return s.updateTask(taskID, func(_ *Data, t *Task) error {
		list, err := items(t, stageID)
		if err != nil {
			return err
		}
		for i := range *list {
			if (*list)[i].ID == itemID {
				(*list)[i].Done = done
				return nil
			}
		}
		return errors.New("пункт не найден")
	})
}

// AddItem добавляет пункт только в эту задачу; шаблон не меняется.
func (s *Store) AddItem(taskID, stageID, text string) (Task, error) {
	text, err := cleanText(text, "пункт чек-листа", maxItemLen, true)
	if err != nil {
		return Task{}, err
	}
	return s.updateTask(taskID, func(_ *Data, t *Task) error {
		list, err := items(t, stageID)
		if err != nil {
			return err
		}
		*list = append(*list, ChecklistItem{ID: newID(), Text: text})
		return nil
	})
}

// RemoveItem убирает пункт только из этой задачи; шаблон не меняется.
func (s *Store) RemoveItem(taskID, stageID, itemID string) (Task, error) {
	return s.updateTask(taskID, func(_ *Data, t *Task) error {
		list, err := items(t, stageID)
		if err != nil {
			return err
		}
		for i := range *list {
			if (*list)[i].ID == itemID {
				*list = append((*list)[:i], (*list)[i+1:]...)
				return nil
			}
		}
		return errors.New("пункт не найден")
	})
}

// для тестов: фиксированное «сейчас»
func (s *Store) setNow(fn func() time.Time) { s.now = fn }
