package main

import (
	"fmt"
	"strings"
)

func (s *Store) CreateProject(name string) (Project, error) {
	name, err := cleanText(name, "название проекта", maxNameLen, true)
	if err != nil {
		return Project{}, err
	}
	var p Project
	err = s.mutate(func(d *Data) error {
		if err := uniqueProjectName(d, name, ""); err != nil {
			return err
		}
		p = Project{ID: newID(), Name: name}
		d.Projects = append(d.Projects, p)
		return nil
	})
	return p, err
}

func (s *Store) RenameProject(id, name string) (Project, error) {
	name, err := cleanText(name, "название проекта", maxNameLen, true)
	if err != nil {
		return Project{}, err
	}
	var p Project
	err = s.mutate(func(d *Data) error {
		proj, _, err := d.project(id)
		if err != nil {
			return err
		}
		if err := uniqueProjectName(d, name, id); err != nil {
			return err
		}
		proj.Name = name
		p = *proj
		return nil
	})
	return p, err
}

// DeleteProject удаляет пустой проект. Проект с задачами удалить нельзя:
// задачи не должны пропадать молча.
func (s *Store) DeleteProject(id string) error {
	return s.mutate(func(d *Data) error {
		_, i, err := d.project(id)
		if err != nil {
			return err
		}
		n := 0
		for _, t := range d.Tasks {
			if t.ProjectID == id {
				n++
			}
		}
		if n > 0 {
			return fmt.Errorf("в проекте есть задачи (%d) — сначала удалите их или перенесите в другой проект", n)
		}
		d.Projects = append(d.Projects[:i], d.Projects[i+1:]...)
		return nil
	})
}

func uniqueProjectName(d *Data, name, exceptID string) error {
	for _, p := range d.Projects {
		if p.ID != exceptID && strings.EqualFold(p.Name, name) {
			return fmt.Errorf("проект «%s» уже есть", p.Name)
		}
	}
	return nil
}
