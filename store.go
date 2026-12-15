package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const dataVersion = 2

var (
	errProjectNotFound = errors.New("проект не найден")
	errLabelNotFound   = errors.New("метка не найдена")
	errTaskNotFound    = errors.New("задача не найдена")
)

// Store хранит все данные в одном JSON-файле и перезаписывает его после
// каждого изменения.
type Store struct {
	mu   sync.Mutex
	path string
	data Data
	now  func() time.Time
}

// DataPath — путь к файлу данных: %APPDATA%\todo-list\tracker.json.
// Переменная окружения TRACKER_DATA его переопределяет (удобно для проверок).
func DataPath() (string, error) {
	if p := os.Getenv("TRACKER_DATA"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "todo-list", "tracker.json"), nil
}

// OpenStore читает файл данных. Нет файла — создаёт его со стартовыми данными.
// Файл повреждён — переименовывает его в *.broken-<время> и начинает заново.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, now: time.Now}

	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return s, s.reset(seedData())
	case err != nil:
		return nil, fmt.Errorf("чтение %s: %w", path, err)
	}

	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		backup := path + ".broken-" + time.Now().Format("20060102-150405")
		if rerr := os.Rename(path, backup); rerr != nil {
			return nil, fmt.Errorf("файл данных повреждён (%v), и сохранить его копию не удалось: %w", err, rerr)
		}
		return s, s.reset(seedData())
	}
	if d.Version < 2 {
		if err := migrateV1(raw, &d); err != nil {
			return nil, err
		}
		fillNils(&d)
		return s, s.reset(d)
	}
	fillNils(&d)
	s.data = d
	return s, nil
}

func (s *Store) reset(d Data) error {
	fillNils(&d)
	if err := writeJSONAtomic(s.path, d); err != nil {
		return fmt.Errorf("не удалось создать файл данных: %w", err)
	}
	s.data = d
	return nil
}

// Snapshot возвращает независимую копию всех данных.
func (s *Store) Snapshot() Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneData(s.data)
}

// mutate применяет fn к копии данных, записывает её на диск и только после
// успешной записи делает текущей. При любой ошибке данные не меняются.
func (s *Store) mutate(fn func(d *Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := cloneData(s.data)
	if err := fn(&next); err != nil {
		return err
	}
	fillNils(&next)
	if err := writeJSONAtomic(s.path, next); err != nil {
		return fmt.Errorf("не удалось сохранить данные: %w", err)
	}
	s.data = next
	return nil
}

func cloneData(d Data) Data {
	raw, err := json.Marshal(d)
	if err != nil {
		panic(err) // в Data нет типов, которые не сериализуются
	}
	var c Data
	if err := json.Unmarshal(raw, &c); err != nil {
		panic(err)
	}
	fillNils(&c)
	return c
}

// fillNils заменяет nil-срезы пустыми, чтобы в JS приходило [] вместо null.
func fillNils(d *Data) {
	if d.Version == 0 {
		d.Version = dataVersion
	}
	if d.Projects == nil {
		d.Projects = []Project{}
	}
	if d.Labels == nil {
		d.Labels = []Label{}
	}
	if d.Tasks == nil {
		d.Tasks = []Task{}
	}
	for i := range d.Labels {
		if d.Labels[i].Stages == nil {
			d.Labels[i].Stages = []LabelStage{}
		}
		for j := range d.Labels[i].Stages {
			if d.Labels[i].Stages[j].Items == nil {
				d.Labels[i].Stages[j].Items = []StageItem{}
			}
		}
	}
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if t.Stages == nil {
			t.Stages = []TaskStage{}
		}
		if t.Checklist == nil {
			t.Checklist = []ChecklistItem{}
		}
		for j := range t.Stages {
			if t.Stages[j].Items == nil {
				t.Stages[j].Items = []ChecklistItem{}
			}
		}
	}
}

func writeJSONAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tracker-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// ---------- поиск ----------

func (d *Data) project(id string) (*Project, int, error) {
	for i := range d.Projects {
		if d.Projects[i].ID == id {
			return &d.Projects[i], i, nil
		}
	}
	return nil, -1, errProjectNotFound
}

func (d *Data) label(id string) (*Label, int, error) {
	for i := range d.Labels {
		if d.Labels[i].ID == id {
			return &d.Labels[i], i, nil
		}
	}
	return nil, -1, errLabelNotFound
}

func (d *Data) task(id string) (*Task, int, error) {
	for i := range d.Tasks {
		if d.Tasks[i].ID == id {
			return &d.Tasks[i], i, nil
		}
	}
	return nil, -1, errTaskNotFound
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
