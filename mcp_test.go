package main

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpClient struct {
	t  *testing.T
	cs *mcp.ClientSession
}

func newMCPClient(t *testing.T, s *Store) *mcpClient {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := newMCPServer(s).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return &mcpClient{t, cs}
}

// call вызывает инструмент; ok=false — инструмент вернул ошибку (её текст в text).
func (c *mcpClient) call(name string, args any) (out map[string]any, text string, ok bool) {
	c.t.Helper()
	res, err := c.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		c.t.Fatalf("%s: протокольная ошибка: %v", name, err)
	}
	for _, ct := range res.Content {
		if tc, isText := ct.(*mcp.TextContent); isText {
			text += tc.Text
		}
	}
	if res.IsError {
		return nil, text, false
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		c.t.Fatalf("%s: ответ не JSON: %v\n%s", name, err, text)
	}
	return out, text, true
}

func (c *mcpClient) must(name string, args any) map[string]any {
	c.t.Helper()
	out, text, ok := c.call(name, args)
	if !ok {
		c.t.Fatalf("%s(%v): %s", name, args, text)
	}
	return out
}

func (c *mcpClient) mustFail(name string, args any, want string) string {
	c.t.Helper()
	_, text, ok := c.call(name, args)
	if ok || !strings.Contains(text, want) {
		c.t.Fatalf("%s(%v): ожидалась ошибка с «%s», получено ok=%v: %s", name, args, want, ok, text)
	}
	return text
}

func TestMCPTools(t *testing.T) {
	s, _ := newTestStore(t)
	c := newMCPClient(t, s)

	tools, err := c.cs.ListTools(context.Background(), nil)
	if err != nil || len(tools.Tools) < 15 {
		t.Fatalf("инструментов: %d, %v", len(tools.Tools), err)
	}

	proj := c.must("create_project", map[string]any{"name": "Канал"})
	if !strings.HasPrefix(proj["link"].(string), "todo-list://project/") {
		t.Errorf("ссылка на проект: %v", proj["link"])
	}

	past := todayDate().AddDate(0, 0, -3).Format(dateLayout)
	task := c.must("create_task", map[string]any{"project": "канал", "title": "Видео 1", "label": "YouTube-видео", "deadline": past})
	id := task["id"].(string)
	if task["overdue"] != true || task["deadlineNote"] != "просрочено на 3 дня" || task["status"] != "todo" {
		t.Errorf("новая просроченная задача: %v", task)
	}
	if got := c.must("list_tasks", map[string]any{"overdueOnly": true}); got["total"].(float64) != 1 {
		t.Errorf("просроченных: %v", got["total"])
	}

	// ссылка — точная ссылка на задачу
	if got := c.must("get_task", map[string]any{"task": "todo-list://task/" + id}); got["title"] != "Видео 1" || len(got["stages"].([]any)) != 7 {
		t.Errorf("get_task по ссылке: %v", got)
	}

	// next у не начатой — берёт в работу на 1-ю стадию, без предупреждений
	started := c.must("set_stage", map[string]any{"task": id, "stage": "next"})
	if started["status"] != "in_progress" || started["warnings"] != nil || !strings.Contains(started["state"].(string), "1/7") {
		t.Errorf("взять в работу через set_stage: %v", started)
	}
	// прыжок на «Озвучку» через две стадии — переход выполнен, но с предупреждениями
	jumped := c.must("set_stage", map[string]any{"task": id, "stage": "озвучка"})
	if w, _ := jumped["warnings"].([]any); len(w) != 2 || !strings.Contains(jumped["state"].(string), "3/7") {
		t.Errorf("прыжок на 3-ю стадию: %v", jumped)
	}

	// пункт из прошлой стадии по части текста
	checked := c.must("check_items", map[string]any{"task": "Видео 1", "items": []string{"угол подачи"}})
	if checked["progress"] != "1/24" {
		t.Errorf("отметка пункта: %v", checked["progress"])
	}
	c.mustFail("check_items", map[string]any{"task": id, "items": []string{"утвердить"}}, "несколько пунктов")
	c.must("add_item", map[string]any{"task": id, "text": "Проверить звук"})
	if got := c.must("get_task", map[string]any{"task": id}); got["progress"] != "1/25" {
		t.Errorf("после add_item: %v", got["progress"])
	}
	c.must("remove_item", map[string]any{"task": id, "item": "проверить звук"})

	// дедлайн: перенос и очистка
	upd := c.must("update_task", map[string]any{"task": id, "deadline": ""})
	if upd["deadline"] != nil || upd["overdue"] != nil {
		t.Errorf("дедлайн должен очиститься: %v", upd)
	}

	done := c.must("complete_task", map[string]any{"task": id})
	if done["status"] != "done" || done["nextStep"] == nil || done["warnings"] == nil {
		t.Errorf("завершение задачи со стадиями: %v", done)
	}
	if n := len(s.Snapshot().Tasks); n != 1 {
		t.Fatalf("следующая задача не должна создаваться сама: задач %d", n)
	}

	next := c.must("create_similar_task", map[string]any{"task": id, "title": "Видео 10"})
	if next["status"] != "todo" || next["progress"] != "0/24" || next["project"] != "Канал" {
		t.Errorf("create_similar_task: %v", next)
	}

	// «Видео 1» — точное совпадение, хотя есть «Видео 10»; «видео» — неоднозначно
	if got := c.must("get_task", map[string]any{"task": "Видео 1"}); got["id"] != id {
		t.Error("точное название должно выигрывать у частичного")
	}
	msg := c.mustFail("get_task", map[string]any{"task": "видео"}, "подходят несколько")
	if !strings.Contains(msg, "todo-list://task/") {
		t.Errorf("в неоднозначности нужны ссылки: %s", msg)
	}
	c.mustFail("get_task", map[string]any{"task": "todo-list://task/nope"}, "не найден")

	// простая задача: метка по умолчанию — без стадий
	simple := c.must("create_task", map[string]any{"project": proj["id"], "title": "Купить микрофон"})
	if simple["label"] != "Простые задачи" {
		t.Errorf("метка по умолчанию: %v", simple["label"])
	}
	c.mustFail("set_stage", map[string]any{"task": simple["id"], "stage": "next"}, "нет стадий")

	ov := c.must("project_overview", map[string]any{"project": proj["link"]})
	if ov["project"] != "Канал" {
		t.Errorf("сводка: %v", ov)
	}
	c.must("delete_task", map[string]any{"task": simple["id"]})
	if n := len(s.Snapshot().Tasks); n != 2 {
		t.Errorf("после удаления задач: %d", n)
	}
}

func TestDeadlineNotes(t *testing.T) {
	day := func(n int) string { return todayDate().AddDate(0, 0, n).Format(dateLayout) }
	cases := map[string]string{day(-1): "просрочено на 1 день", day(-5): "просрочено на 5 дней", day(0): "сегодня", day(1): "завтра", day(22): "через 22 дня"}
	for d, want := range cases {
		if got := deadlineNote(&Task{Deadline: d, Status: StatusTodo}); got != want {
			t.Errorf("%s: %q, ожидалось %q", d, got, want)
		}
	}
	if deadlineNote(&Task{Deadline: day(-3), Status: StatusDone}) != "" {
		t.Error("у завершённой задачи нет просрочки")
	}
}

func TestBOMSkipper(t *testing.T) {
	for _, in := range []string{"\uFEFF{\"a\":1}\n", "{\"a\":1}\n", "\uFEFF", ""} {
		got, err := io.ReadAll(&bomSkipper{r: io.NopCloser(strings.NewReader(in))})
		if err != nil || string(got) != strings.TrimPrefix(in, "\uFEFF") {
			t.Errorf("%q → %q, %v", in, got, err)
		}
	}
}
