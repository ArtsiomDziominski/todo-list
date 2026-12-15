package main

import (
	"fmt"
	"regexp"
	"strings"
)

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// палитра для новых меток без явно выбранного цвета
var labelPalette = []string{"#6366f1", "#0ea5e9", "#10b981", "#f59e0b", "#ef4444", "#ec4899", "#8b5cf6", "#14b8a6"}

func cleanColor(c string, d *Data) (string, error) {
	c = strings.TrimSpace(c)
	if c == "" {
		return labelPalette[len(d.Labels)%len(labelPalette)], nil
	}
	if !colorRe.MatchString(c) {
		return "", fmt.Errorf("неверный цвет %q, нужен формат #RRGGBB", c)
	}
	return strings.ToLower(c), nil
}

// CreateLabel создаёт метку без стадий — задачи с ней простые, пока
// в метку не добавят стадии.
func (s *Store) CreateLabel(name, color string) (Label, error) {
	name, err := cleanText(name, "название метки", maxNameLen, true)
	if err != nil {
		return Label{}, err
	}
	var out Label
	err = s.mutate(func(d *Data) error {
		if err := uniqueLabelName(d, name, ""); err != nil {
			return err
		}
		col, err := cleanColor(color, d)
		if err != nil {
			return err
		}
		out = Label{ID: newID(), Name: name, Color: col, Stages: []LabelStage{}}
		d.Labels = append(d.Labels, out)
		return nil
	})
	return out, err
}

// SaveLabel заменяет название, цвет, стадии и пункты метки целиком (редактор
// присылает весь черновик). Новым стадиям и пунктам ID присваивается здесь.
// Уже созданные задачи хранят свою копию стадий и не меняются.
func (s *Store) SaveLabel(in Label) (Label, error) {
	name, err := cleanText(in.Name, "название метки", maxNameLen, true)
	if err != nil {
		return Label{}, err
	}

	seen := map[string]bool{}
	freshID := func(id string) string {
		if id == "" || seen[id] {
			id = newID()
		}
		seen[id] = true
		return id
	}

	stages := make([]LabelStage, 0, len(in.Stages))
	for i, st := range in.Stages {
		stName, err := cleanText(st.Name, fmt.Sprintf("название стадии №%d", i+1), maxNameLen, true)
		if err != nil {
			return Label{}, err
		}
		items := make([]StageItem, 0, len(st.Items))
		for _, it := range st.Items {
			text, err := cleanText(it.Text, fmt.Sprintf("пункт стадии «%s»", stName), maxItemLen, false)
			if err != nil {
				return Label{}, err
			}
			if text == "" {
				continue // пустые строки из редактора просто отбрасываем
			}
			items = append(items, StageItem{ID: freshID(it.ID), Text: text})
		}
		stages = append(stages, LabelStage{ID: freshID(st.ID), Name: stName, Items: items})
	}

	var out Label
	err = s.mutate(func(d *Data) error {
		lbl, _, err := d.label(in.ID)
		if err != nil {
			return err
		}
		if err := uniqueLabelName(d, name, in.ID); err != nil {
			return err
		}
		col, err := cleanColor(in.Color, d)
		if err != nil {
			return err
		}
		lbl.Name, lbl.Color, lbl.Stages = name, col, stages
		out = *lbl
		return nil
	})
	return out, err
}

// DuplicateLabel копирует метку со стадиями под новыми ID.
func (s *Store) DuplicateLabel(id string) (Label, error) {
	var out Label
	err := s.mutate(func(d *Data) error {
		src, _, err := d.label(id)
		if err != nil {
			return err
		}
		name := src.Name + " (копия)"
		for n := 2; uniqueLabelName(d, name, "") != nil; n++ {
			name = fmt.Sprintf("%s (копия %d)", src.Name, n)
		}
		out = Label{ID: newID(), Name: name, Color: src.Color, Stages: []LabelStage{}}
		for _, st := range src.Stages {
			ns := LabelStage{ID: newID(), Name: st.Name, Items: []StageItem{}}
			for _, it := range st.Items {
				ns.Items = append(ns.Items, StageItem{ID: newID(), Text: it.Text})
			}
			out.Stages = append(out.Stages, ns)
		}
		d.Labels = append(d.Labels, out)
		return nil
	})
	return out, err
}

// DeleteLabel удаляет метку. Если с ней есть задачи, метка уходит в архив
// (archived=true): новые задачи с ней создать нельзя, старые остаются.
func (s *Store) DeleteLabel(id string) (archived bool, err error) {
	err = s.mutate(func(d *Data) error {
		lbl, i, err := d.label(id)
		if err != nil {
			return err
		}
		for _, t := range d.Tasks {
			if t.LabelID == id {
				lbl.Archived = true
				archived = true
				return nil
			}
		}
		d.Labels = append(d.Labels[:i], d.Labels[i+1:]...)
		return nil
	})
	return archived, err
}

func (s *Store) RestoreLabel(id string) error {
	return s.mutate(func(d *Data) error {
		lbl, _, err := d.label(id)
		if err != nil {
			return err
		}
		lbl.Archived = false
		return nil
	})
}

func uniqueLabelName(d *Data, name, exceptID string) error {
	for _, l := range d.Labels {
		if l.ID != exceptID && strings.EqualFold(l.Name, name) {
			return fmt.Errorf("метка «%s» уже есть", l.Name)
		}
	}
	return nil
}
