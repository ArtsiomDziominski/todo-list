package main

import "time"

// Status — общий статус задачи. У задачи со стадиями, пока она «в работе»,
// дополнительно есть текущая стадия (Task.CurrentStage).
type Status string

const (
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
)

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type StageItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type LabelStage struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Items []StageItem `json:"items"`
}

// Label — метка задачи, она же тип повторяющейся работы. Стадии необязательны:
// с ними задача идёт по стадиям (копия на момент создания), без них — простые
// статусы и собственный чек-лист.
// Archived: метка «удалена», но задачи с ней остались; новые задачи с ней
// создавать нельзя, доска для старых работает.
type Label struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Color    string       `json:"color"`
	Stages   []LabelStage `json:"stages"`
	Archived bool         `json:"archived"`
}

type ChecklistItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// TaskStage — копия стадии метки внутри задачи. SourceID — ID стадии метки,
// из которой она скопирована; по нему доска раскладывает задачи по колонкам.
type TaskStage struct {
	ID       string          `json:"id"`
	SourceID string          `json:"sourceId"`
	Name     string          `json:"name"`
	Items    []ChecklistItem `json:"items"`
}

// Task — задача. Есть Stages — задача со стадиями; нет — простая, с Checklist.
// Deadline — "ГГГГ-ММ-ДД" или "" (дедлайн необязателен).
type Task struct {
	ID           string          `json:"id"`
	ProjectID    string          `json:"projectId"`
	LabelID      string          `json:"labelId"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Deadline     string          `json:"deadline"`
	Status       Status          `json:"status"`
	CurrentStage int             `json:"currentStage"`
	Stages       []TaskStage     `json:"stages"`
	Checklist    []ChecklistItem `json:"checklist"`
	CreatedAt    time.Time       `json:"createdAt"`
	StartedAt    *time.Time      `json:"startedAt"`
	CompletedAt  *time.Time      `json:"completedAt"`
}

func (t *Task) hasStages() bool { return len(t.Stages) > 0 }

// Data — всё содержимое файла данных.
type Data struct {
	Version  int       `json:"version"`
	Projects []Project `json:"projects"`
	Labels   []Label   `json:"labels"`
	Tasks    []Task    `json:"tasks"`
}

// TaskInput — поля новой задачи.
type TaskInput struct {
	ProjectID   string `json:"projectId"`
	LabelID     string `json:"labelId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Deadline    string `json:"deadline"`
}

// CopyInput — поля задачи, создаваемой «такой же, как» существующая.
// Все поля приходят из формы, где их можно поправить.
// CopyItems: взять стадии/чек-лист из исходной задачи (включая пункты,
// добавленные вручную); иначе — текущие стадии метки (или пустой чек-лист).
// Отметки всегда сброшены.
type CopyInput struct {
	ProjectID   string `json:"projectId"`
	LabelID     string `json:"labelId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Deadline    string `json:"deadline"`
	CopyItems   bool   `json:"copyItems"`
}

// TaskInfo — редактируемые поля существующей задачи.
type TaskInfo struct {
	ProjectID   string `json:"projectId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Deadline    string `json:"deadline"`
}
