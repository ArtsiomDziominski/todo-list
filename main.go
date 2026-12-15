package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// Интерфейс — обычные HTML/CSS/JS в frontend/dist, без сборщика и npm.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	waitForPreviousInstance(os.Args[1:]) // после обновления: ждём, пока закроется старая версия
	cleanupOldExe()

	path, err := DataPath()
	if err != nil {
		log.Fatalf("не удалось определить папку для данных: %v", err)
	}
	store, err := OpenStore(path)
	if err != nil {
		log.Fatalf("не удалось открыть данные: %v", err)
	}

	app := NewApp(store)
	state := options.Normal
	if startMinimized(os.Args[1:]) {
		state = options.Minimised // запуск из автозагрузки
	}

	err = wails.Run(&options.App{
		Title:     "Трекер",
		Width:     1360,
		Height:    860,
		MinWidth:  980,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 23, G: 25, B: 31, A: 1},
		OnStartup:        app.startup,
		WindowStartState: state,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               lockID(path), // одно окно на один файл данных
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { app.showWindow() },
		},
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			Theme: windows.SystemDefault,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// lockID — имя блокировки «одно окно»: своё для каждого файла данных.
func lockID(dataPath string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(dataPath)))
	return "todo-list-tracker-" + hex.EncodeToString(sum[:8])
}
