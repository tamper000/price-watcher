package app

import (
	"os"
	"path/filepath"
	"sync"

	"price-watcher/internal/assets"
	"price-watcher/internal/cookies"
	"price-watcher/internal/tray"
)

type trayController struct {
	app *App
	mu  sync.Mutex
}

func (a *App) startTray() {
	paths, err := cookies.Resolve()
	if err != nil {
		return
	}
	iconDir := filepath.Join(paths.DataDir, "icons")
	if err := os.MkdirAll(iconDir, 0o700); err != nil {
		return
	}
	if err := os.WriteFile(filepath.Join(iconDir, "price-watcher.png"), assets.Icon, 0o600); err != nil {
		return
	}
	controller := &trayController{app: a}
	a.mu.Lock()
	a.tray = controller
	a.mu.Unlock()
	tray.Init(iconDir, tray.Handlers{
		Open: a.showWindow,
		Collect: func() {
			if err := a.CollectAll(); err != nil {
				controller.setStatus(err.Error())
			}
		},
		Quit: func() { go a.quit() },
	})
	controller.setStatus(a.currentStatus())
}

func (t *trayController) setStatus(text string) {
	tray.SetStatus(text)
}

func (t *trayController) quit() {
	tray.Close()
}
