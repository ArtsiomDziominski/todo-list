package main

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

// Окно и чат — два Store на одном файле. Ни одна правка не должна затереть другую.
func TestTwoStoresDoNotOverwriteEachOther(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.json")
	window := res(OpenStore(path)).get(t)
	chat := res(OpenStore(path)).get(t)

	p := res(window.CreateProject("Канал")).get(t)
	// чат ещё не видел проект в памяти, но перед записью перечитает файл
	task := res(chat.CreateTask(TaskInput{ProjectID: p.ID, LabelID: simpleLabel(t, chat).ID, Title: "Из чата"})).get(t)
	res(window.CreateProject("Дом")).get(t)

	d := res(OpenStore(path)).get(t).Snapshot()
	if len(d.Projects) != 2 || len(d.Tasks) != 1 || d.Tasks[0].ID != task.ID {
		t.Fatalf("правки потерялись: проектов %d, задач %d", len(d.Projects), len(d.Tasks))
	}
	if !window.ChangedOnDisk() && len(window.Snapshot().Tasks) != 1 {
		t.Error("окно должно увидеть задачу, созданную чатом")
	}
	if got := window.Snapshot().Tasks; len(got) != 1 {
		t.Errorf("Snapshot должен перечитать файл: задач %d", len(got))
	}
}

func TestParallelWritersKeepAllChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.json")
	stores := []*Store{res(OpenStore(path)).get(t), res(OpenStore(path)).get(t), res(OpenStore(path)).get(t)}
	p := res(stores[0].CreateProject("П")).get(t)
	label := simpleLabel(t, stores[0]).ID

	const perStore = 15
	var wg sync.WaitGroup
	errs := make(chan error, len(stores)*perStore)
	for i, s := range stores {
		wg.Add(1)
		go func(i int, s *Store) {
			defer wg.Done()
			for n := 0; n < perStore; n++ {
				if _, err := s.CreateTask(TaskInput{ProjectID: p.ID, LabelID: label, Title: fmt.Sprintf("s%d-%d", i, n)}); err != nil {
					errs <- err
				}
			}
		}(i, s)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := len(res(OpenStore(path)).get(t).Snapshot().Tasks); got != len(stores)*perStore {
		t.Fatalf("задач %d, ожидалось %d — часть записей затёрта", got, len(stores)*perStore)
	}
}
