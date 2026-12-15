package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCP-режим: `todo-list.exe --mcp` — сервер Model Context Protocol поверх
// stdin/stdout. Его запускает Claude (Desktop или Code), и модель в чате
// получает инструменты для работы с задачами. Сеть не используется.
// Данные — тот же файл, что у окна; Store сам следит, чтобы окно и чат
// не затирали правки друг друга.

const mcpFlag = "--mcp"

const linkScheme = "todo-list://"

func taskLink(id string) string    { return linkScheme + "task/" + id }
func projectLink(id string) string { return linkScheme + "project/" + id }

const mcpInstructions = `Трекер задач пользователя (локальный, данные на его компьютере).

Устройство:
- Проекты содержат задачи. У каждой задачи одна метка.
- Метка со стадиями — шаблон: задача проходит стадии по порядку, у каждой стадии чек-лист.
  Метка без стадий — простые статусы «не начата / в работе / готово» и общий чек-лист задачи.
- Стадии копируются в задачу при создании: правка метки меняет только новые задачи.

Ссылки:
- todo-list://task/<id> и todo-list://project/<id> — точные ссылки. Если пользователь прислал ссылку,
  используйте её как есть в параметрах task/project. Задачу или проект можно указать и названием.
- Если пользователь сказал, что разговор про конкретный проект (прислал ссылку на проект), работайте
  в его рамках: фильтруйте по нему и создавайте задачи в нём, пока он не скажет иное.
- В ответах давайте ссылки todo-list://… — по ним задача или проект открываются в приложении.

Правила:
- Даты — ГГГГ-ММ-ДД. Сегодняшняя дата есть в ответах инструментов (поле today).
- Переход стадии и завершение с неотмеченными пунктами не блокируются, но инструмент вернёт warnings —
  обязательно сообщите о них пользователю.
- После завершения задачи со стадиями спросите: «Создать следующую задачу по этому шаблону?».
  Следующую задачу создавайте (create_similar_task) только после явного «да». Сами — никогда.
- Удаляйте задачи только по прямой просьбе пользователя.`

// runMCP запускает сервер и блокируется, пока клиент не закроет соединение.
func runMCP() error {
	path, err := DataPath()
	if err != nil {
		return err
	}
	store, err := OpenStore(path)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// IOTransport вместо StdioTransport — чтобы пропустить BOM, который
	// некоторые клиенты на Windows пишут в начало потока.
	t := &mcp.IOTransport{Reader: &bomSkipper{r: os.Stdin}, Writer: nopWriteCloser{os.Stdout}}
	return newMCPServer(store).Run(ctx, t)
}

// bomSkipper убирает UTF-8 BOM в самом начале входного потока.
type bomSkipper struct {
	r       io.ReadCloser
	started bool
	buf     []byte
}

func (b *bomSkipper) Read(p []byte) (int, error) {
	if !b.started {
		b.started = true
		head := make([]byte, 3)
		n, err := io.ReadAtLeast(b.r, head, 1)
		head = head[:n]
		for n < 3 && err == nil && bytes.HasPrefix(utf8BOM, head) { // BOM мог прийти частями
			var m int
			m, err = b.r.Read(head[n:3])
			n += m
			head = head[:n]
		}
		b.buf = bytes.TrimPrefix(head, utf8BOM)
		if len(b.buf) == 0 && err != nil {
			return 0, err
		}
	}
	if len(b.buf) > 0 {
		n := copy(p, b.buf)
		b.buf = b.buf[n:]
		return n, nil
	}
	return b.r.Read(p)
}

func (b *bomSkipper) Close() error { return b.r.Close() }

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if strings.EqualFold(a, flag) {
			return true
		}
	}
	return false
}

// ---------- представления для модели ----------

type taskBrief struct {
	ID           string `json:"id"`
	Link         string `json:"link"`
	Title        string `json:"title"`
	Project      string `json:"project"`
	Label        string `json:"label"`
	Status       Status `json:"status"`
	State        string `json:"state"`
	Deadline     string `json:"deadline,omitempty"`
	DeadlineNote string `json:"deadlineNote,omitempty"`
	Overdue      bool   `json:"overdue,omitempty"`
	Progress     string `json:"progress,omitempty"`
}

type itemView struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type stageView struct {
	Number  int        `json:"number"`
	Name    string     `json:"name"`
	Current bool       `json:"current,omitempty"`
	Done    string     `json:"done"`
	Items   []itemView `json:"items"`
}

type taskFull struct {
	taskBrief
	ProjectID   string      `json:"projectId"`
	ProjectLink string      `json:"projectLink"`
	Description string      `json:"description,omitempty"`
	Stages      []stageView `json:"stages,omitempty"`
	Checklist   []itemView  `json:"checklist,omitempty"`
	CreatedAt   string      `json:"createdAt"`
	StartedAt   string      `json:"startedAt,omitempty"`
	CompletedAt string      `json:"completedAt,omitempty"`
	Today       string      `json:"today"`
	Warnings    []string    `json:"warnings,omitempty"`
	NextStep    string      `json:"nextStep,omitempty"`
}

func todayDate() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func todayISO() string { return todayDate().Format(dateLayout) }

// daysLeft — сколько дней до дедлайна (отрицательное — просрочено).
func daysLeft(deadline string) (int, bool) {
	t, err := time.ParseInLocation(dateLayout, deadline, time.Local)
	if err != nil {
		return 0, false
	}
	return int(math.Round(t.Sub(todayDate()).Hours() / 24)), true
}

func pluralDays(n int) string {
	n10, n100 := n%10, n%100
	switch {
	case n10 == 1 && n100 != 11:
		return fmt.Sprintf("%d день", n)
	case n10 >= 2 && n10 <= 4 && (n100 < 12 || n100 > 14):
		return fmt.Sprintf("%d дня", n)
	default:
		return fmt.Sprintf("%d дней", n)
	}
}

func isOverdueTask(t *Task) bool {
	n, ok := daysLeft(t.Deadline)
	return ok && t.Status != StatusDone && n < 0
}

func deadlineNote(t *Task) string {
	n, ok := daysLeft(t.Deadline)
	if !ok || t.Status == StatusDone {
		return ""
	}
	switch {
	case n < 0:
		return "просрочено на " + pluralDays(-n)
	case n == 0:
		return "сегодня"
	case n == 1:
		return "завтра"
	default:
		return "через " + pluralDays(n)
	}
}

func itemsOf(t *Task) []ChecklistItem {
	if !t.hasStages() {
		return t.Checklist
	}
	var all []ChecklistItem
	for _, st := range t.Stages {
		all = append(all, st.Items...)
	}
	return all
}

func countDoneItems(items []ChecklistItem) (done, total int) {
	for _, it := range items {
		if it.Done {
			done++
		}
	}
	return done, len(items)
}

func stateText(t *Task) string {
	switch t.Status {
	case StatusTodo:
		return "не начата"
	case StatusDone:
		return "готово"
	}
	if t.hasStages() && t.CurrentStage < len(t.Stages) {
		return fmt.Sprintf("в работе: стадия %d/%d «%s»", t.CurrentStage+1, len(t.Stages), t.Stages[t.CurrentStage].Name)
	}
	return "в работе"
}

func briefOf(d *Data, t *Task) taskBrief {
	b := taskBrief{
		ID: t.ID, Link: taskLink(t.ID), Title: t.Title, Status: t.Status, State: stateText(t),
		Deadline: t.Deadline, DeadlineNote: deadlineNote(t), Overdue: isOverdueTask(t),
	}
	if p, _, err := d.project(t.ProjectID); err == nil {
		b.Project = p.Name
	}
	if l, _, err := d.label(t.LabelID); err == nil {
		b.Label = l.Name
	}
	if done, total := countDoneItems(itemsOf(t)); total > 0 {
		b.Progress = fmt.Sprintf("%d/%d", done, total)
	}
	return b
}

func itemViews(items []ChecklistItem) []itemView {
	out := make([]itemView, 0, len(items))
	for _, it := range items {
		out = append(out, itemView{ID: it.ID, Text: it.Text, Done: it.Done})
	}
	return out
}

func stamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

func fullOf(d *Data, t *Task) taskFull {
	f := taskFull{
		taskBrief: briefOf(d, t), ProjectID: t.ProjectID, ProjectLink: projectLink(t.ProjectID),
		Description: t.Description, CreatedAt: stamp(&t.CreatedAt), StartedAt: stamp(t.StartedAt),
		CompletedAt: stamp(t.CompletedAt), Today: todayISO(),
	}
	if t.hasStages() {
		for i, st := range t.Stages {
			done, total := countDoneItems(st.Items)
			f.Stages = append(f.Stages, stageView{
				Number: i + 1, Name: st.Name, Current: t.Status == StatusInProgress && i == t.CurrentStage,
				Done: fmt.Sprintf("%d/%d", done, total), Items: itemViews(st.Items),
			})
		}
	} else {
		f.Checklist = itemViews(t.Checklist)
	}
	return f
}

// ---------- поиск по ссылке, ID или названию ----------

type named struct{ id, name, hint string }

// pick находит одно совпадение: точная ссылка/ID → точное название → часть названия.
func pick(kind, ref, linkPrefix string, all []named) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("не указан(а) %s", kind)
	}
	id := strings.TrimSuffix(strings.TrimPrefix(ref, linkScheme+linkPrefix), "/")
	for _, n := range all {
		if n.id == id {
			return n.id, nil
		}
	}
	if strings.HasPrefix(ref, linkScheme) {
		return "", fmt.Errorf("%s по ссылке %s не найден(а) — возможно, удалён(а)", kind, ref)
	}
	low := strings.ToLower(ref)
	for _, match := range []func(string) bool{
		func(name string) bool { return strings.ToLower(name) == low },
		func(name string) bool { return strings.Contains(strings.ToLower(name), low) },
	} {
		var found []named
		for _, n := range all {
			if match(n.name) {
				found = append(found, n)
			}
		}
		switch {
		case len(found) == 1:
			return found[0].id, nil
		case len(found) > 1:
			var b strings.Builder
			fmt.Fprintf(&b, "под «%s» подходят несколько (%s) — уточните или передайте ссылку:", ref, kind)
			for i, n := range found {
				if i == 10 {
					fmt.Fprintf(&b, "\n…и ещё %d", len(found)-10)
					break
				}
				fmt.Fprintf(&b, "\n- %s%s — %s", n.name, n.hint, linkScheme+linkPrefix+n.id)
			}
			return "", errors.New(b.String())
		}
	}
	return "", fmt.Errorf("%s «%s» не найден(а)", kind, ref)
}

func resolveTask(d *Data, ref string) (*Task, error) {
	all := make([]named, 0, len(d.Tasks))
	for _, t := range d.Tasks {
		hint := ""
		if p, _, err := d.project(t.ProjectID); err == nil {
			hint = " (проект «" + p.Name + "», " + stateText(&t) + ")"
		}
		all = append(all, named{t.ID, t.Title, hint})
	}
	id, err := pick("задача", ref, "task/", all)
	if err != nil {
		return nil, err
	}
	t, _, err := d.task(id)
	return t, err
}

func resolveProject(d *Data, ref string) (*Project, error) {
	all := make([]named, 0, len(d.Projects))
	for _, p := range d.Projects {
		all = append(all, named{p.ID, p.Name, ""})
	}
	id, err := pick("проект", ref, "project/", all)
	if err != nil {
		return nil, err
	}
	p, _, err := d.project(id)
	return p, err
}

func resolveLabel(d *Data, ref string) (*Label, error) {
	all := make([]named, 0, len(d.Labels))
	for _, l := range d.Labels {
		all = append(all, named{l.ID, l.Name, ""})
	}
	id, err := pick("метка", ref, "label/", all)
	if err != nil {
		return nil, err
	}
	l, _, err := d.label(id)
	return l, err
}

// resolveStage: номер (с 1), "next"/"prev" или название стадии.
func resolveStage(t *Task, ref string) (int, error) {
	if !t.hasStages() {
		return 0, errors.New("у этой задачи нет стадий (метка без стадий) — меняйте статус: start_task / complete_task")
	}
	ref = strings.TrimSpace(strings.ToLower(ref))
	cur := t.CurrentStage
	if t.Status == StatusTodo {
		cur = -1
	}
	switch ref {
	case "next", "следующая", "дальше":
		return cur + 1, nil
	case "prev", "previous", "предыдущая", "назад":
		return cur - 1, nil
	}
	if n, err := strconv.Atoi(ref); err == nil {
		return n - 1, nil
	}
	all := make([]named, 0, len(t.Stages))
	for i, st := range t.Stages {
		all = append(all, named{strconv.Itoa(i), st.Name, ""})
	}
	id, err := pick("стадия", ref, "stage/", all)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(id)
}

type itemRef struct {
	stageID string // "" — чек-лист простой задачи
	item    ChecklistItem
}

// resolveItem ищет пункт: по ID; иначе по тексту — сначала в текущей стадии,
// потом во всей задаче.
func resolveItem(t *Task, ref string) (itemRef, error) {
	ref = strings.TrimSpace(ref)
	var scopes [][]itemRef
	if t.hasStages() {
		var cur, all []itemRef
		for i, st := range t.Stages {
			for _, it := range st.Items {
				r := itemRef{st.ID, it}
				all = append(all, r)
				if t.Status == StatusInProgress && i == t.CurrentStage {
					cur = append(cur, r)
				}
			}
		}
		scopes = [][]itemRef{cur, all}
	} else {
		var list []itemRef
		for _, it := range t.Checklist {
			list = append(list, itemRef{"", it})
		}
		scopes = [][]itemRef{list}
	}
	for _, r := range scopes[len(scopes)-1] {
		if r.item.ID == ref {
			return r, nil
		}
	}
	low := strings.ToLower(ref)
	for _, scope := range scopes {
		for _, match := range []func(string) bool{
			func(s string) bool { return strings.ToLower(s) == low },
			func(s string) bool { return strings.Contains(strings.ToLower(s), low) },
		} {
			var found []itemRef
			for _, r := range scope {
				if match(r.item.Text) {
					found = append(found, r)
				}
			}
			if len(found) == 1 {
				return found[0], nil
			}
			if len(found) > 1 {
				names := make([]string, 0, len(found))
				for _, r := range found {
					names = append(names, "«"+r.item.Text+"» (id "+r.item.ID+")")
				}
				return itemRef{}, fmt.Errorf("под «%s» подходят несколько пунктов: %s — уточните", ref, strings.Join(names, ", "))
			}
		}
	}
	return itemRef{}, fmt.Errorf("пункт «%s» не найден в задаче «%s»", ref, t.Title)
}

// uncheckedWarnings — неотмеченные пункты в стадиях [from, to).
func uncheckedWarnings(t *Task, from, to int) []string {
	var out []string
	if !t.hasStages() {
		for _, it := range t.Checklist {
			if !it.Done {
				out = append(out, "не отмечено: «"+it.Text+"»")
			}
		}
		return out
	}
	for i := max(from, 0); i < to && i < len(t.Stages); i++ {
		var open []string
		for _, it := range t.Stages[i].Items {
			if !it.Done {
				open = append(open, "«"+it.Text+"»")
			}
		}
		if len(open) > 0 {
			out = append(out, fmt.Sprintf("стадия %d «%s»: не отмечено %s", i+1, t.Stages[i].Name, strings.Join(open, ", ")))
		}
	}
	return out
}

// ---------- сервер и инструменты ----------

type taskRef struct {
	Task string `json:"task" jsonschema:"задача: ссылка todo-list://task/<id>, id или название"`
}

type listTasksIn struct {
	Project       string `json:"project,omitempty" jsonschema:"проект: ссылка todo-list://project/<id>, id или название"`
	Label         string `json:"label,omitempty" jsonschema:"метка: id или название"`
	Status        string `json:"status,omitempty" jsonschema:"active (по умолчанию: не начатые и в работе), todo, in_progress, done или all"`
	OverdueOnly   bool   `json:"overdueOnly,omitempty" jsonschema:"только просроченные"`
	DueWithinDays *int   `json:"dueWithinDays,omitempty" jsonschema:"только с дедлайном не позже чем через N дней (включая просроченные)"`
	Query         string `json:"query,omitempty" jsonschema:"поиск по названию и описанию"`
	Limit         int    `json:"limit,omitempty" jsonschema:"сколько задач вернуть, по умолчанию 50"`
}

type projectRef struct {
	Project string `json:"project" jsonschema:"проект: ссылка todo-list://project/<id>, id или название"`
}

type createTaskIn struct {
	Project     string `json:"project" jsonschema:"проект: ссылка, id или название"`
	Title       string `json:"title" jsonschema:"название задачи"`
	Label       string `json:"label,omitempty" jsonschema:"метка (id или название); по умолчанию — первая метка без стадий"`
	Deadline    string `json:"deadline,omitempty" jsonschema:"дедлайн ГГГГ-ММ-ДД, необязательно"`
	Description string `json:"description,omitempty" jsonschema:"описание, необязательно"`
}

type updateTaskIn struct {
	Task        string  `json:"task" jsonschema:"задача: ссылка, id или название"`
	Title       *string `json:"title,omitempty" jsonschema:"новое название"`
	Description *string `json:"description,omitempty" jsonschema:"новое описание (пустая строка — очистить)"`
	Deadline    *string `json:"deadline,omitempty" jsonschema:"новый дедлайн ГГГГ-ММ-ДД (пустая строка — убрать дедлайн)"`
	Project     *string `json:"project,omitempty" jsonschema:"перенести в другой проект"`
}

type setStageIn struct {
	Task  string `json:"task" jsonschema:"задача: ссылка, id или название"`
	Stage string `json:"stage" jsonschema:"next, prev, номер стадии (с 1) или её название"`
}

type checkItemsIn struct {
	Task  string   `json:"task" jsonschema:"задача: ссылка, id или название"`
	Items []string `json:"items" jsonschema:"пункты: id или текст (можно часть); сначала ищутся в текущей стадии"`
	Done  *bool    `json:"done,omitempty" jsonschema:"true — отметить (по умолчанию), false — снять отметку"`
}

type addItemIn struct {
	Task  string `json:"task" jsonschema:"задача: ссылка, id или название"`
	Text  string `json:"text" jsonschema:"текст пункта"`
	Stage string `json:"stage,omitempty" jsonschema:"стадия (номер или название); по умолчанию текущая, у не начатой — первая"`
}

type removeItemIn struct {
	Task string `json:"task" jsonschema:"задача: ссылка, id или название"`
	Item string `json:"item" jsonschema:"пункт: id или текст"`
}

type similarIn struct {
	Task        string `json:"task" jsonschema:"исходная задача: ссылка, id или название"`
	Title       string `json:"title" jsonschema:"название новой задачи"`
	Project     string `json:"project,omitempty" jsonschema:"проект; по умолчанию тот же"`
	Label       string `json:"label,omitempty" jsonschema:"метка; по умолчанию та же"`
	Deadline    string `json:"deadline,omitempty" jsonschema:"дедлайн ГГГГ-ММ-ДД, необязательно"`
	Description string `json:"description,omitempty" jsonschema:"описание; по умолчанию как у исходной"`
	CopyItems   bool   `json:"copyItems,omitempty" jsonschema:"скопировать стадии и пункты исходной задачи (с её ручными правками), отметки сброшены"`
}

type nameIn struct {
	Name string `json:"name" jsonschema:"название"`
}

type labelIn struct {
	Name  string `json:"name" jsonschema:"название метки"`
	Color string `json:"color,omitempty" jsonschema:"цвет #RRGGBB, необязательно"`
}

type empty struct{}

func readOnly(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true}
}

func edits(title string, destructive bool) *mcp.ToolAnnotations {
	f := false
	a := &mcp.ToolAnnotations{Title: title, OpenWorldHint: &f}
	if !destructive {
		a.DestructiveHint = &f
	}
	return a
}

func newMCPServer(s *Store) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "todo-list", Title: "Трекер задач", Version: appVersion},
		&mcp.ServerOptions{Instructions: mcpInstructions})

	// результат по задаче после изменения
	result := func(id string, warnings []string) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, _, err := d.task(id)
		if err != nil {
			return nil, nil, err
		}
		f := fullOf(&d, t)
		f.Warnings = warnings
		return nil, f, nil
	}

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_projects", Description: "Список проектов: число активных, просроченных и с дедлайном сегодня-завтра, ссылки.",
		Annotations: readOnly("Проекты"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		type row struct {
			ID      string `json:"id"`
			Link    string `json:"link"`
			Name    string `json:"name"`
			Active  int    `json:"active"`
			Overdue int    `json:"overdue"`
			DueSoon int    `json:"dueSoon"`
		}
		rows := []row{}
		for _, p := range d.Projects {
			r := row{ID: p.ID, Link: projectLink(p.ID), Name: p.Name}
			for i := range d.Tasks {
				t := &d.Tasks[i]
				if t.ProjectID != p.ID || t.Status == StatusDone {
					continue
				}
				r.Active++
				if isOverdueTask(t) {
					r.Overdue++
				} else if n, ok := daysLeft(t.Deadline); ok && n <= 1 {
					r.DueSoon++
				}
			}
			rows = append(rows, r)
		}
		return nil, map[string]any{"today": todayISO(), "projects": rows}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "project_overview",
		Description: "Сводка по проекту: сколько задач в каком статусе и на какой стадии, просроченные, с дедлайном в ближайшие 7 дней, в работе.",
		Annotations: readOnly("Сводка по проекту"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectRef) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		p, err := resolveProject(&d, in.Project)
		if err != nil {
			return nil, nil, err
		}
		counts := map[string]int{}
		byStage := map[string]int{}
		overdue, soon, working := []taskBrief{}, []taskBrief{}, []taskBrief{}
		tasks := tasksSorted(&d, func(t *Task) bool { return t.ProjectID == p.ID })
		for _, t := range tasks {
			counts[string(t.Status)]++
			if t.Status == StatusDone {
				continue
			}
			b := briefOf(&d, t)
			key := b.Label + ": " + b.State
			byStage[key]++
			if t.Status == StatusInProgress {
				working = append(working, b)
			}
			if b.Overdue {
				overdue = append(overdue, b)
			} else if n, ok := daysLeft(t.Deadline); ok && n <= 7 {
				soon = append(soon, b)
			}
		}
		return nil, map[string]any{
			"today": todayISO(), "project": p.Name, "id": p.ID, "link": projectLink(p.ID),
			"counts": counts, "activeByState": byStage, "overdue": overdue, "dueWithin7Days": soon, "inProgress": working,
		}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_labels", Description: "Метки (типы задач) и их стадии. Метка без стадий — простые задачи.",
		Annotations: readOnly("Метки"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		type row struct {
			ID       string   `json:"id"`
			Name     string   `json:"name"`
			Stages   []string `json:"stages"`
			Archived bool     `json:"archived,omitempty"`
		}
		rows := []row{}
		for _, l := range d.Labels {
			r := row{ID: l.ID, Name: l.Name, Stages: []string{}, Archived: l.Archived}
			for _, st := range l.Stages {
				r.Stages = append(r.Stages, st.Name)
			}
			rows = append(rows, r)
		}
		return nil, map[string]any{"labels": rows}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_tasks",
		Description: "Задачи с фильтрами, по дедлайну (без дедлайна — в конце). По умолчанию — активные (не начатые и в работе).",
		Annotations: readOnly("Задачи"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listTasksIn) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		var projectID, labelID string
		if in.Project != "" {
			p, err := resolveProject(&d, in.Project)
			if err != nil {
				return nil, nil, err
			}
			projectID = p.ID
		}
		if in.Label != "" {
			l, err := resolveLabel(&d, in.Label)
			if err != nil {
				return nil, nil, err
			}
			labelID = l.ID
		}
		status := strings.ToLower(strings.TrimSpace(in.Status))
		switch status {
		case "", "active", "todo", "in_progress", "done", "all":
		default:
			return nil, nil, fmt.Errorf("неизвестный статус %q: active, todo, in_progress, done или all", in.Status)
		}
		q := strings.ToLower(strings.TrimSpace(in.Query))
		tasks := tasksSorted(&d, func(t *Task) bool {
			switch {
			case projectID != "" && t.ProjectID != projectID,
				labelID != "" && t.LabelID != labelID,
				(status == "" || status == "active") && t.Status == StatusDone,
				status != "" && status != "active" && status != "all" && string(t.Status) != status,
				in.OverdueOnly && !isOverdueTask(t),
				q != "" && !strings.Contains(strings.ToLower(t.Title+" "+t.Description), q):
				return false
			}
			if in.DueWithinDays != nil {
				n, ok := daysLeft(t.Deadline)
				return ok && n <= *in.DueWithinDays
			}
			return true
		})
		limit := in.Limit
		if limit <= 0 {
			limit = 50
		}
		out := []taskBrief{}
		for i, t := range tasks {
			if i == limit {
				break
			}
			out = append(out, briefOf(&d, t))
		}
		return nil, map[string]any{"today": todayISO(), "total": len(tasks), "tasks": out}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "get_task", Description: "Задача целиком: описание, стадии с пунктами и их id, чек-лист, даты.",
		Annotations: readOnly("Задача"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in taskRef) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		return nil, fullOf(&d, t), nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_task",
		Description: "Создать задачу (статус «не начата»). Если у метки есть стадии, задача получит их копию.",
		Annotations: edits("Создать задачу", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createTaskIn) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		p, err := resolveProject(&d, in.Project)
		if err != nil {
			return nil, nil, err
		}
		labelID := ""
		if in.Label != "" {
			l, err := resolveLabel(&d, in.Label)
			if err != nil {
				return nil, nil, err
			}
			labelID = l.ID
		} else {
			for _, l := range d.Labels {
				if !l.Archived && len(l.Stages) == 0 {
					labelID = l.ID
					break
				}
			}
			if labelID == "" {
				return nil, nil, errors.New("укажите метку (list_labels): метки без стадий нет")
			}
		}
		t, err := s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: labelID, Title: in.Title, Deadline: in.Deadline, Description: in.Description})
		if err != nil {
			return nil, nil, err
		}
		return result(t.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_task",
		Description: "Изменить название, описание, дедлайн или проект задачи. Передавайте только то, что меняется.",
		Annotations: edits("Изменить задачу", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateTaskIn) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		info := TaskInfo{ProjectID: t.ProjectID, Title: t.Title, Description: t.Description, Deadline: t.Deadline}
		if in.Title != nil {
			info.Title = *in.Title
		}
		if in.Description != nil {
			info.Description = *in.Description
		}
		if in.Deadline != nil {
			info.Deadline = *in.Deadline
		}
		if in.Project != nil {
			p, err := resolveProject(&d, *in.Project)
			if err != nil {
				return nil, nil, err
			}
			info.ProjectID = p.ID
		}
		if _, err := s.UpdateTaskInfo(t.ID, info); err != nil {
			return nil, nil, err
		}
		return result(t.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "start_task", Description: "Взять в работу: «не начата» → «в работе»; задача со стадиями встаёт на первую стадию.",
		Annotations: edits("Взять в работу", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in taskRef) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		if _, err := s.StartTask(t.ID); err != nil {
			return nil, nil, err
		}
		return result(t.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "set_stage",
		Description: "Перевести задачу со стадиями на другую стадию (next, prev, номер или название). " +
			"Не начатая берётся в работу, завершённая открывается снова. Если в пропускаемых стадиях есть " +
			"неотмеченные пункты, переход всё равно выполняется, а в warnings — список: сообщите его пользователю.",
		Annotations: edits("Сменить стадию", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setStageIn) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		target, err := resolveStage(t, in.Stage)
		if err != nil {
			return nil, nil, err
		}
		if target < 0 || target >= len(t.Stages) {
			return nil, nil, fmt.Errorf("нет такой стадии: у задачи стадии 1–%d (для завершения — complete_task)", len(t.Stages))
		}
		from := t.CurrentStage
		if t.Status == StatusTodo {
			from = 0
		}
		var warnings []string
		if t.Status != StatusDone && target > from {
			warnings = uncheckedWarnings(t, from, target)
		}
		if _, err := s.SetStage(t.ID, target); err != nil {
			return nil, nil, err
		}
		return result(t.ID, warnings)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "complete_task",
		Description: "Завершить задачу. Неотмеченные пункты не мешают, но возвращаются в warnings — сообщите о них. " +
			"Для задачи со стадиями после этого спросите пользователя «Создать следующую задачу по этому шаблону?» " +
			"и создавайте её только после явного «да».",
		Annotations: edits("Завершить задачу", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in taskRef) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		warnings := uncheckedWarnings(t, 0, len(t.Stages))
		if _, err := s.CompleteTask(t.ID); err != nil {
			return nil, nil, err
		}
		res, out, err := result(t.ID, warnings)
		if f, ok := out.(taskFull); ok && t.hasStages() {
			f.NextStep = "Спросите пользователя: «Создать следующую задачу по этому шаблону?». " +
				"Только при ответе «да» вызовите create_similar_task (название и дедлайн уточните у пользователя)."
			out = f
		}
		return res, out, err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "reopen_task", Description: "Вернуть завершённую задачу в работу (стадия сохраняется).",
		Annotations: edits("Открыть снова", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in taskRef) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		if _, err := s.ReopenTask(t.ID); err != nil {
			return nil, nil, err
		}
		return result(t.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "check_items",
		Description: "Отметить пункты чек-листа (или снять отметку, done=false). Пункты — id или текст; текст сначала ищется в текущей стадии.",
		Annotations: edits("Отметить пункты", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in checkItemsIn) (*mcp.CallToolResult, any, error) {
		if len(in.Items) == 0 {
			return nil, nil, errors.New("не указаны пункты")
		}
		done := in.Done == nil || *in.Done
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		refs := make([]itemRef, 0, len(in.Items))
		for _, ref := range in.Items {
			r, err := resolveItem(t, ref)
			if err != nil {
				return nil, nil, err // ничего не меняем, пока все пункты не найдены
			}
			refs = append(refs, r)
		}
		for _, r := range refs {
			if _, err := s.SetItemDone(t.ID, r.stageID, r.item.ID, done); err != nil {
				return nil, nil, err
			}
		}
		return result(t.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "add_item",
		Description: "Добавить пункт в чек-лист этой задачи (метка не меняется). У задачи со стадиями — в указанную или текущую стадию.",
		Annotations: edits("Добавить пункт", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addItemIn) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		stageID := ""
		if t.hasStages() {
			idx := 0
			if t.Status == StatusInProgress {
				idx = t.CurrentStage
			}
			if in.Stage != "" {
				if idx, err = resolveStage(t, in.Stage); err != nil {
					return nil, nil, err
				}
				if idx < 0 || idx >= len(t.Stages) {
					return nil, nil, fmt.Errorf("нет такой стадии: у задачи стадии 1–%d", len(t.Stages))
				}
			}
			stageID = t.Stages[idx].ID
		} else if in.Stage != "" {
			return nil, nil, errors.New("у этой задачи нет стадий — пункт добавляется в её чек-лист, stage не нужен")
		}
		if _, err := s.AddItem(t.ID, stageID, in.Text); err != nil {
			return nil, nil, err
		}
		return result(t.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "remove_item", Description: "Убрать пункт из чек-листа этой задачи (метка не меняется).",
		Annotations: edits("Убрать пункт", true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in removeItemIn) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		r, err := resolveItem(t, in.Item)
		if err != nil {
			return nil, nil, err
		}
		if _, err := s.RemoveItem(t.ID, r.stageID, r.item.ID); err != nil {
			return nil, nil, err
		}
		return result(t.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "create_similar_task",
		Description: "Создать задачу «такую же», как указанная: тот же проект и метка (можно поменять), статус «не начата», " +
			"отметки сброшены. Это и есть «следующая задача по шаблону» — вызывайте только после явного согласия пользователя.",
		Annotations: edits("Создать такую же", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in similarIn) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		cp := CopyInput{ProjectID: t.ProjectID, LabelID: t.LabelID, Title: in.Title, Description: t.Description, Deadline: in.Deadline, CopyItems: in.CopyItems}
		if in.Project != "" {
			p, err := resolveProject(&d, in.Project)
			if err != nil {
				return nil, nil, err
			}
			cp.ProjectID = p.ID
		}
		if in.Label != "" {
			l, err := resolveLabel(&d, in.Label)
			if err != nil {
				return nil, nil, err
			}
			cp.LabelID = l.ID
		}
		if in.Description != "" {
			cp.Description = in.Description
		}
		nt, err := s.CreateTaskFrom(t.ID, cp)
		if err != nil {
			return nil, nil, err
		}
		return result(nt.ID, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "delete_task", Description: "Удалить задачу безвозвратно. Только по прямой просьбе пользователя.",
		Annotations: edits("Удалить задачу", true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in taskRef) (*mcp.CallToolResult, any, error) {
		d := s.Snapshot()
		t, err := resolveTask(&d, in.Task)
		if err != nil {
			return nil, nil, err
		}
		if err := s.DeleteTask(t.ID); err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"deleted": t.Title, "id": t.ID}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "create_project", Description: "Создать проект.",
		Annotations: edits("Создать проект", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in nameIn) (*mcp.CallToolResult, any, error) {
		p, err := s.CreateProject(in.Name)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"id": p.ID, "name": p.Name, "link": projectLink(p.ID)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_label",
		Description: "Создать метку без стадий (задачи с ней — простые). Стадии пользователь добавляет в приложении: «Проекты и метки».",
		Annotations: edits("Создать метку", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in labelIn) (*mcp.CallToolResult, any, error) {
		l, err := s.CreateLabel(in.Name, in.Color)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"id": l.ID, "name": l.Name, "color": l.Color}, nil
	})

	return server
}

// tasksSorted — задачи под фильтр, по дедлайну (без дедлайна — в конце), затем по названию.
func tasksSorted(d *Data, keep func(*Task) bool) []*Task {
	var out []*Task
	for i := range d.Tasks {
		if keep(&d.Tasks[i]) {
			out = append(out, &d.Tasks[i])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.Deadline == "" && b.Deadline != "":
			return false
		case a.Deadline != "" && b.Deadline == "":
			return true
		case a.Deadline != b.Deadline:
			return a.Deadline < b.Deadline
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	})
	return out
}
