package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"instrument-workbench/internal/catalog"
	"instrument-workbench/internal/desktop"
	"instrument-workbench/internal/pythonblock"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	config, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	data := filepath.Join(config, "InstrumentWorkbench")
	if err := os.MkdirAll(data, 0700); err != nil {
		log.Fatal(err)
	}
	store, err := catalog.Open(filepath.Join(data, "workspace.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	executable, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	python := pythonblock.Runner{
		Executable: filepath.Join(filepath.Dir(executable), "runtime", "python", "python.exe"),
		TempDir:    data,
	}
	app := application.New(application.Options{
		Name:        "Instrument Workbench",
		Description: "Редактор схем обработки измерений",
		Services:    []application.Service{application.NewService(desktop.NewService(store, python))},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(data, "WebView2")},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Конвейер измерений",
		Width:            1200,
		Height:           760,
		MinWidth:         760,
		MinHeight:        480,
		BackgroundColour: application.NewRGB(33, 33, 36),
		URL:              "/",
		EnableFileDrop:   true,
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		details := event.Context().DropTargetDetails()
		if details == nil || details.ElementID != "workflow-board" {
			return
		}
		app.Event.Emit("workbench:csv-drop", map[string]any{
			"x": details.X, "y": details.Y, "paths": event.Context().DroppedFiles(),
		})
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
