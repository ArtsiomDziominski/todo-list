package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// waitPIDFlag: перезапущенный после обновления процесс сначала ждёт, пока
// закроется старый, — иначе блокировка «одно окно» отдала бы фокус старому.
const waitPIDFlag = "--wait-pid="

var (
	installing sync.Mutex
	installed  string // версия, уже установленная этим процессом (ждём перезапуска)
)

// CheckUpdate проверяет, есть ли на GitHub версия новее этой.
func (a *App) CheckUpdate() (UpdateInfo, error) {
	return newUpdater().check(a.ctxOrBackground(), appVersion)
}

// InstallUpdate скачивает новую версию, проверяет SHA-256, заменяет exe
// и перезапускает приложение. auto=true — обновление при запуске: новый
// процесс получает те же аргументы (например, --minimized).
func (a *App) InstallUpdate(auto bool) (string, error) {
	if _, ok := parseVersion(appVersion); !ok {
		return "", errors.New("это сборка для разработки — она не обновляется")
	}
	if !installing.TryLock() {
		return "", errors.New("обновление уже устанавливается")
	}
	defer installing.Unlock()
	if installed != "" {
		return installed, nil // повторный вызов (например, страница загрузилась дважды) — уже всё сделано
	}

	exe, err := exePath()
	if err != nil {
		return "", err
	}
	version, err := newUpdater().install(a.ctxOrBackground(), appVersion, exe)
	if err != nil {
		return "", err
	}
	installed = version
	if err := restart(exe, auto); err != nil {
		return version, fmt.Errorf("версия %s установлена, но перезапустить не удалось — откройте программу заново: %w", version, err)
	}
	// даём интерфейсу получить ответ, затем закрываемся
	go func() {
		time.Sleep(300 * time.Millisecond)
		if a.ctx != nil {
			wruntime.Quit(a.ctx)
		} else {
			os.Exit(0)
		}
	}()
	return version, nil
}

// OpenReleasePage открывает страницу релиза в браузере (только github.com).
func (a *App) OpenReleasePage(url string) error {
	if !strings.HasPrefix(url, "https://github.com/"+updateRepo+"/") {
		return errors.New("неизвестная ссылка")
	}
	if a.ctx != nil {
		wruntime.BrowserOpenURL(a.ctx, url)
	}
	return nil
}

func restart(exe string, keepArgs bool) error {
	var args []string
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, waitPIDFlag) || (!keepArgs && strings.EqualFold(arg, minimizedFlag)) {
			continue
		}
		args = append(args, arg)
	}
	args = append(args, waitPIDFlag+strconv.Itoa(os.Getpid()))
	cmd := exec.Command(exe, args...)
	cmd.Env = os.Environ()
	return cmd.Start()
}

// waitForPreviousInstance: если запущены с --wait-pid=N — ждём выхода N.
func waitForPreviousInstance(args []string) {
	for _, arg := range args {
		if pid, err := strconv.Atoi(strings.TrimPrefix(arg, waitPIDFlag)); strings.HasPrefix(arg, waitPIDFlag) && err == nil {
			waitPID(pid, 15*time.Second)
		}
	}
}
