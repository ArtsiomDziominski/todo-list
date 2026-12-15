package main

import "context"

// App — тонкая прослойка для Wails: каждый метод доступен из JS как
// window.go.main.App.<Метод>(...) и возвращает Promise. Ошибка из Go
// превращается в отклонённый Promise с текстом ошибки.
// Вся логика — в Store (projects.go, labels.go, tasks.go).
type App struct {
	ctx   context.Context
	store *Store
}

func NewApp(store *Store) *App { return &App{store: store} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	go a.watchData(ctx) // правки из чата (MCP) — сразу в окно
}

func (a *App) ctxOrBackground() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) GetData() Data { return a.store.Snapshot() }

// --- проекты ---

func (a *App) CreateProject(name string) (Project, error) { return a.store.CreateProject(name) }
func (a *App) RenameProject(id, name string) (Project, error) {
	return a.store.RenameProject(id, name)
}
func (a *App) DeleteProject(id string) error { return a.store.DeleteProject(id) }

// --- метки ---

func (a *App) CreateLabel(name, color string) (Label, error)    { return a.store.CreateLabel(name, color) }
func (a *App) SaveLabel(l Label) (Label, error)                 { return a.store.SaveLabel(l) }
func (a *App) DuplicateLabel(id string) (Label, error)          { return a.store.DuplicateLabel(id) }
func (a *App) DeleteLabel(id string) (archived bool, err error) { return a.store.DeleteLabel(id) }
func (a *App) RestoreLabel(id string) error                     { return a.store.RestoreLabel(id) }

// --- задачи ---

func (a *App) CreateTask(in TaskInput) (Task, error) { return a.store.CreateTask(in) }
func (a *App) CreateNextTask(fromID, title, deadline string) (Task, error) {
	return a.store.CreateNextTask(fromID, title, deadline)
}
func (a *App) CreateTaskFrom(fromID string, in CopyInput) (Task, error) {
	return a.store.CreateTaskFrom(fromID, in)
}
func (a *App) UpdateTaskInfo(id string, in TaskInfo) (Task, error) {
	return a.store.UpdateTaskInfo(id, in)
}
func (a *App) DeleteTask(id string) error { return a.store.DeleteTask(id) }

func (a *App) StartTask(id string) (Task, error)           { return a.store.StartTask(id) }
func (a *App) NextStage(id string) (Task, error)           { return a.store.NextStage(id) }
func (a *App) PrevStage(id string) (Task, error)           { return a.store.PrevStage(id) }
func (a *App) SetStage(id string, index int) (Task, error) { return a.store.SetStage(id, index) }
func (a *App) CompleteTask(id string) (Task, error)        { return a.store.CompleteTask(id) }
func (a *App) ReopenTask(id string) (Task, error)          { return a.store.ReopenTask(id) }
func (a *App) ResetTask(id string) (Task, error)           { return a.store.ResetTask(id) }

func (a *App) SetItemDone(taskID, stageID, itemID string, done bool) (Task, error) {
	return a.store.SetItemDone(taskID, stageID, itemID, done)
}
func (a *App) AddItem(taskID, stageID, text string) (Task, error) {
	return a.store.AddItem(taskID, stageID, text)
}
func (a *App) RemoveItem(taskID, stageID, itemID string) (Task, error) {
	return a.store.RemoveItem(taskID, stageID, itemID)
}
