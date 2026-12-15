package main

import (
	"encoding/json"
	"fmt"
)

// migrateV1 переводит файл версии 1 (шаблоны + простые задачи без шаблона)
// в версию 2 (метки): каждый шаблон становится меткой со стадиями, задачи без
// шаблона получают метку «Простые задачи» без стадий.
func migrateV1(raw []byte, d *Data) error {
	var old struct {
		Templates []struct {
			ID       string       `json:"id"`
			Name     string       `json:"name"`
			Stages   []LabelStage `json:"stages"`
			Archived bool         `json:"archived"`
		} `json:"templates"`
		Tasks []struct {
			ID         string `json:"id"`
			TemplateID string `json:"templateId"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return fmt.Errorf("миграция данных: %w", err)
	}

	d.Labels = []Label{}
	for i, t := range old.Templates {
		d.Labels = append(d.Labels, Label{
			ID: t.ID, Name: t.Name, Stages: t.Stages, Archived: t.Archived,
			Color: labelPalette[i%len(labelPalette)],
		})
	}
	simple := Label{ID: newID(), Name: "Простые задачи", Color: "#6366f1", Stages: []LabelStage{}}
	for uniqueLabelName(d, simple.Name, "") != nil {
		simple.Name += " (2)"
	}
	d.Labels = append(d.Labels, simple)

	tplOf := map[string]string{}
	for _, t := range old.Tasks {
		tplOf[t.ID] = t.TemplateID
	}
	for i := range d.Tasks {
		if id := tplOf[d.Tasks[i].ID]; id != "" {
			d.Tasks[i].LabelID = id
		} else {
			d.Tasks[i].LabelID = simple.ID
		}
	}
	d.Version = dataVersion
	return nil
}
