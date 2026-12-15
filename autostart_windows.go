//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Автозапуск — значение в HKCU\...\Run: Windows запускает команду при входе
// пользователя. Права администратора не нужны.
const (
	runKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "TodoListTracker"
)

// readAutostart: включён ли автозапуск, с флагом ли «свёрнутым» и указывает
// ли запись на этот же exe (если exe перенесли — запись устарела).
func readAutostart() (enabled, minimized, samePath bool, err error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, false, false, nil
		}
		return false, false, false, err
	}
	defer k.Close()
	cmd, _, err := k.GetStringValue(runValueName)
	if errors.Is(err, registry.ErrNotExist) {
		return false, false, false, nil
	}
	if err != nil {
		return false, false, false, err
	}
	exe, _ := exePath()
	return true, strings.Contains(cmd, minimizedFlag), exe != "" && strings.Contains(strings.ToLower(cmd), strings.ToLower(exe)), nil
}

func writeAutostart(enabled, minimized bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("реестр недоступен: %w", err)
	}
	defer k.Close()
	if !enabled {
		if err := k.DeleteValue(runValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("не удалось выключить автозапуск: %w", err)
		}
		return nil
	}
	exe, err := exePath()
	if err != nil {
		return err
	}
	cmd := `"` + exe + `"`
	if minimized {
		cmd += " " + minimizedFlag
	}
	if err := k.SetStringValue(runValueName, cmd); err != nil {
		return fmt.Errorf("не удалось включить автозапуск: %w", err)
	}
	return nil
}

func exePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("не удалось узнать путь к программе: %w", err)
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

const autostartSupported = true
