package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"price-watcher/internal/assets"
	"price-watcher/internal/collector"
	"price-watcher/internal/cookies"
	"price-watcher/internal/imagecache"
	"price-watcher/internal/marketplace"
	"price-watcher/internal/scheduler"
	"price-watcher/internal/storage"
)

type CollectionStatus struct {
	Collecting bool     `json:"collecting"`
	LastRun    *float64 `json:"lastRun"`
	NextRun    *float64 `json:"nextRun"`
	LastStatus string   `json:"lastStatus"`
}

type App struct {
	store     *storage.Store
	collector *collector.Collector
	scheduler *scheduler.Scheduler
	images    *imagecache.Cache

	mu         sync.Mutex
	ctx        context.Context
	rootCtx    context.Context
	cancel     context.CancelFunc
	settings   storedSettings
	lastStatus string
	tray       *trayController
}

func New(store *storage.Store) *App {
	rootCtx, cancel := context.WithCancel(context.Background())
	application := &App{
		store:      store,
		rootCtx:    rootCtx,
		cancel:     cancel,
		settings:   loadStoredSettings(),
		lastStatus: "Сбор ещё не запускался",
	}
	application.collector = collector.New(store, &collector.MoliFetcher{Timeout: 40 * time.Second})
	application.collector.SetRequestDelay(time.Duration(application.settings.RequestDelaySeconds) * time.Second)
	application.collector.OnEvent = application.onCollectorEvent
	if cache, err := imagecache.New(); err == nil {
		application.images = cache
		application.collector.OnImage = func(imageURL string) { go cache.Ensure(imageURL) }
	}
	application.scheduler = scheduler.New(application.collector.CollectAll)
	application.prepareDataDir()
	return application
}

func (a *App) prepareDataDir() {
	if paths, err := cookies.Resolve(); err == nil {
		_ = paths.Prepare()
	}
}

func (a *App) startup(ctx context.Context) {
	a.prepareDataDir()
	a.mu.Lock()
	a.ctx = ctx
	interval := time.Duration(a.settings.IntervalMinutes) * time.Minute
	collectOnStart := a.settings.CollectOnStart
	a.mu.Unlock()

	a.scheduler.Start(a.rootCtx, interval)
	a.startTray()
	if collectOnStart {
		_ = a.CollectAll()
	}
}

func (a *App) shutdown(context.Context) {
	a.cancel()
	a.scheduler.Stop(5 * time.Second)
	a.collector.Wait(5 * time.Second)
	if a.tray != nil {
		a.tray.quit()
	}
	_ = a.store.Close()
}

func (a *App) onCollectorEvent(event collector.Event) {
	a.mu.Lock()
	status := a.lastStatus
	switch event.Type {
	case "result":
		status = fmt.Sprintf("Последний товар: %s", event.Status)
	case "started":
		status = fmt.Sprintf("Проверено 0 из %d", event.Total)
	case "done":
		if event.Error != "" {
			status = event.Error
		} else {
			status = fmt.Sprintf("Проверено %d из %d", event.Done, event.Total)
		}
	}
	a.lastStatus = status
	ctx := a.ctx
	tray := a.tray
	text := a.lastStatus
	a.mu.Unlock()
	if tray != nil {
		tray.setStatus(text)
	}
	if ctx != nil {
		runtime.EventsEmit(ctx, "collect", event)
	}
}

func (a *App) emitChanged(productID string) {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx != nil {
		runtime.EventsEmit(ctx, "collect", collector.Event{Type: "changed", ProductID: productID})
	}
}

func (a *App) ListProducts() ([]storage.Product, error) {
	return a.store.ListProducts(true)
}

func (a *App) GetProduct(id string) (storage.Product, error) {
	return a.store.GetProduct(id)
}

func (a *App) GetProductImage(id string) (string, error) {
	product, err := a.store.GetProduct(id)
	if err != nil {
		return "", err
	}
	if product.ImageURL == "" {
		return "", errors.New("Изображение ещё не получено.")
	}
	if a.images == nil {
		return "", errors.New("Кеш изображений недоступен.")
	}
	return a.images.DataURL(product.ImageURL)
}

func (a *App) AddProduct(url string) (storage.Product, error) {
	product, err := a.collector.AddProduct(a.rootCtx, url)
	if err != nil {
		return storage.Product{}, err
	}
	a.emitChanged(product.ID)
	return product, nil
}

func (a *App) RemoveProduct(id string) error {
	if err := a.store.RemoveProduct(id); err != nil {
		return err
	}
	a.emitChanged(id)
	return nil
}

func (a *App) CollectProduct(id string) (storage.Product, error) {
	return a.collector.CollectProduct(a.rootCtx, id)
}

func (a *App) CollectAll() error {
	if a.collector.Collecting() {
		return collector.ErrBusy
	}
	go func() {
		if err := a.collector.CollectAll(a.rootCtx); err != nil && !errors.Is(err, collector.ErrBusy) {
			a.onCollectorEvent(collector.Event{Type: "done", Error: err.Error()})
		}
	}()
	return nil
}

func (a *App) GetSamples(id, rangeKey string) ([]storage.Sample, error) {
	return a.store.GetSamples(id, rangeKey, collector.Now())
}

func (a *App) RecordPrice(id, price string) error {
	cents, err := marketplace.Kopecks(price)
	if err != nil {
		return err
	}
	if err := a.store.RecordManual(id, cents, collector.Now()); err != nil {
		return err
	}
	a.emitChanged(id)
	return nil
}

func (a *App) GetSettings() (Settings, error) {
	paths, err := cookies.Resolve()
	if err != nil {
		return Settings{}, err
	}
	a.mu.Lock()
	stored := a.settings
	a.mu.Unlock()
	return Settings{
		IntervalMinutes:     stored.IntervalMinutes,
		CollectOnStart:      stored.CollectOnStart,
		RequestDelaySeconds: stored.RequestDelaySeconds,
		DBPath:              a.store.Path(),
		DataDir:             paths.DataDir,
	}, nil
}

func (a *App) SaveSettings(settings Settings) error {
	stored := storedSettings{
		IntervalMinutes:     settings.IntervalMinutes,
		CollectOnStart:      settings.CollectOnStart,
		RequestDelaySeconds: settings.RequestDelaySeconds,
	}
	if err := validateSettings(stored); err != nil {
		return err
	}
	if err := saveStoredSettings(stored); err != nil {
		return fmt.Errorf("Не удалось сохранить настройки: %w", err)
	}
	a.collector.SetRequestDelay(time.Duration(stored.RequestDelaySeconds) * time.Second)
	a.mu.Lock()
	a.settings = stored
	ctx := a.ctx
	a.mu.Unlock()
	if ctx != nil {
		a.scheduler.Start(a.rootCtx, time.Duration(stored.IntervalMinutes)*time.Minute)
	}
	return nil
}

func (a *App) ImportCookies(path string) error {
	if err := cookies.Import(path); err != nil {
		return err
	}
	return nil
}

func (a *App) GetCollectionStatus() CollectionStatus {
	last, next := a.scheduler.Status()
	status := CollectionStatus{
		Collecting: a.collector.Collecting(),
		LastStatus: a.currentStatus(),
	}
	if last != nil {
		value := float64(last.UnixNano()) / 1e9
		status.LastRun = &value
	}
	if next != nil {
		value := float64(next.UnixNano()) / 1e9
		status.NextRun = &value
	}
	return status
}

func (a *App) currentStatus() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastStatus
}

func (a *App) GetActivity(limit int) ([]storage.Activity, error) {
	return a.store.RecentSamples(limit)
}

func (a *App) showWindow() {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil {
		return
	}
	runtime.WindowShow(ctx)
	runtime.WindowUnminimise(ctx)
}

func (a *App) quit() {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx != nil {
		runtime.Quit(ctx)
	}
}

func Run(startInTray bool) {
	store, err := storage.Open(storage.DefaultDBPath())
	if err != nil {
		log.Fatal(err)
	}
	application := New(store)
	err = wails.Run(&options.App{
		Title:             "Price Watcher",
		Width:             1100,
		Height:            760,
		MinWidth:          720,
		MinHeight:         560,
		HideWindowOnClose: true,
		StartHidden:       startInTray,
		BackgroundColour:  &options.RGBA{R: 248, G: 249, B: 250, A: 255},
		AssetServer:       &assetserver.Options{Assets: assets.FS},
		OnStartup:         application.startup,
		OnShutdown:        application.shutdown,
		Bind:              []any{application},
	})
	if err != nil {
		_ = store.Close()
		log.Fatal(err)
	}
}
