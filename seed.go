package main

// seedData — стартовые данные: метка «YouTube-видео» со стадиями из ТЗ и
// метка «Простые задачи» без стадий. Это обычные метки — их можно
// переименовать, изменить или удалить. Проектов нет, первый создаёт пользователь.
func seedData() Data {
	stages := []struct {
		name  string
		items []string
	}{
		{"Тема", []string{"Выбрать тему", "Определить угол подачи", "Придумать рабочее название"}},
		{"Сценарий", []string{"Собрать факты с источниками", "Написать сценарий", "Проверить порядок событий", "Утвердить"}},
		{"Озвучка", []string{"Записать", "Прослушать спорные места", "Переозвучить неудачные фразы"}},
		{"Раскадровка", []string{"Написать раскадровку", "Сделать стоп-кадры", "Утвердить"}},
		{"Монтаж", []string{"Собрать сцены", "Проверить синхронность картинки и голоса", "Свести музыку", "Отрендерить"}},
		{"Упаковка", []string{"Описание с главами", "Теги", "Обложки", "Shorts"}},
		{"Публикация", []string{"Загрузить видео", "Вставить ссылку в Shorts", "Выложить Shorts"}},
	}

	video := Label{ID: newID(), Name: "YouTube-видео", Color: "#ef4444", Stages: []LabelStage{}}
	for _, st := range stages {
		stage := LabelStage{ID: newID(), Name: st.name, Items: []StageItem{}}
		for _, it := range st.items {
			stage.Items = append(stage.Items, StageItem{ID: newID(), Text: it})
		}
		video.Stages = append(video.Stages, stage)
	}
	simple := Label{ID: newID(), Name: "Простые задачи", Color: "#6366f1", Stages: []LabelStage{}}

	return Data{
		Version:  dataVersion,
		Projects: []Project{},
		Labels:   []Label{video, simple},
		Tasks:    []Task{},
	}
}
