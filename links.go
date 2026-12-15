package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Ссылки todo-list://task/<id> и todo-list://project/<id>.
// Приложение регистрирует схему в Windows (HKCU, без прав администратора),
// поэтому клик по ссылке — например, в ответе модели в чате — открывает
// трекер на нужной задаче. Если трекер уже открыт, блокировка «одно окно»
// передаёт ссылку в него (OnSecondInstanceLaunch).

var (
	linkMu      sync.Mutex
	pendingLink string // ссылка из аргументов запуска — интерфейс заберёт её при старте
)

func linkFromArgs(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(strings.ToLower(a), linkScheme) {
			return a
		}
	}
	return ""
}

// TakeLink отдаёт ссылку, с которой запущено приложение (один раз).
func (a *App) TakeLink() string {
	linkMu.Lock()
	defer linkMu.Unlock()
	l := pendingLink
	pendingLink = ""
	return l
}

// onSecondInstance — второй запуск (ярлык, ссылка): показать окно и открыть ссылку.
func (a *App) onSecondInstance(args []string) {
	a.showWindow()
	if l := linkFromArgs(args); l != "" && a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "open-link", l)
	}
}

// CopyText кладёт текст в буфер обмена (ссылки на задачи и проекты).
func (a *App) CopyText(text string) error {
	if a.ctx == nil {
		return nil
	}
	return wruntime.ClipboardSetText(a.ctx, text)
}

// watchData раз в секунду проверяет, не изменил ли файл кто-то другой
// (MCP-сервер чата), и просит интерфейс перечитать данные.
func (a *App) watchData(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if a.store.ChangedOnDisk() {
				wruntime.EventsEmit(ctx, "data-changed")
			}
		}
	}
}

// ---------- подключение к чату ----------

// MCPInfo — готовые настройки для Claude Desktop и Claude Code.
type MCPInfo struct {
	ExePath       string `json:"exePath"`
	DesktopConfig string `json:"desktopConfig"`
	CodeCommand   string `json:"codeCommand"`
	LinksEnabled  bool   `json:"linksEnabled"`
}

func (a *App) GetMCPInfo() (MCPInfo, error) {
	exe, err := exePath()
	if err != nil {
		return MCPInfo{}, err
	}
	cfg := map[string]any{"mcpServers": map[string]any{"todo-list": map[string]any{"command": exe, "args": []string{mcpFlag}}}}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	return MCPInfo{
		ExePath:       exe,
		DesktopConfig: string(raw),
		CodeCommand:   `claude mcp add --scope user todo-list -- "` + exe + `" ` + mcpFlag,
		LinksEnabled:  linkSchemeRegistered(exe),
	}, nil
}
