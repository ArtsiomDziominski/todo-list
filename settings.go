package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// minimizedFlag добавляется к команде автозапуска: окно стартует свёрнутым.
const minimizedFlag = "--minimized"

// appVersion при релизной сборке подставляется из тега:
// -ldflags "-X main.appVersion=1.2.3" (см. .github/workflows/release.yml).
var appVersion = "dev"

// Settings — то, что показывает экран «Настройки». Тема хранится в самом
// интерфейсе (localStorage), здесь — то, что живёт вне него.
type Settings struct {
	AutostartSupported bool   `json:"autostartSupported"`
	Autostart          bool   `json:"autostart"`
	AutostartMinimized bool   `json:"autostartMinimized"`
	AutostartStale     bool   `json:"autostartStale"` // запись указывает на другой exe
	DataPath           string `json:"dataPath"`
	Version            string `json:"version"`
}

func (a *App) GetSettings() (Settings, error) {
	on, min, same, err := readAutostart()
	if err != nil {
		return Settings{}, fmt.Errorf("не удалось прочитать настройки автозапуска: %w", err)
	}
	return Settings{
		AutostartSupported: autostartSupported,
		Autostart:          on,
		AutostartMinimized: min,
		AutostartStale:     on && !same,
		DataPath:           a.store.path,
		Version:            appVersion,
	}, nil
}

// SetAutostart включает/выключает запуск вместе с Windows (для текущего
// пользователя). Запись указывает на exe, из которого запущено приложение.
func (a *App) SetAutostart(enabled, minimized bool) (Settings, error) {
	if err := writeAutostart(enabled, minimized); err != nil {
		return Settings{}, err
	}
	return a.GetSettings()
}

// OpenDataFolder открывает папку с файлом данных в Проводнике.
func (a *App) OpenDataFolder() error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("открыть папку можно только в Windows: %s", filepath.Dir(a.store.path))
	}
	// explorer возвращает код 1 даже при успехе — ошибку запуска не проверяем
	_ = exec.Command("explorer", "/select,", a.store.path).Start()
	return nil
}

// showWindow — второй запуск (например, ярлыком при работающем автозапуске)
// не открывает новое окно, а разворачивает уже открытое.
func (a *App) showWindow() {
	if a.ctx == nil {
		return
	}
	wruntime.WindowUnminimise(a.ctx)
	wruntime.WindowShow(a.ctx)
}

func startMinimized(args []string) bool {
	for _, arg := range args {
		if strings.EqualFold(arg, minimizedFlag) {
			return true
		}
	}
	return false
}
