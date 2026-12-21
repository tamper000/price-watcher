package collector

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"price-watcher/internal/marketplace"
	"price-watcher/internal/storage"
)

var ErrBusy = errors.New("Сбор уже выполняется.")

type Event struct {
	Type      string `json:"type"`
	ProductID string `json:"productId,omitempty"`
	Status    string `json:"status,omitempty"`
	Price     *int64 `json:"price,omitempty"`
	Done      int    `json:"done,omitempty"`
	Total     int    `json:"total,omitempty"`
	Error     string `json:"error,omitempty"`
}

const DefaultRequestDelay = 5 * time.Second

type Collector struct {
	store        *storage.Store
	fetcher      Fetcher
	mu           sync.Mutex
	wg           sync.WaitGroup
	collecting   atomic.Bool
	requestDelay atomic.Int64
	OnEvent      func(Event)
	OnImage      func(string)
}

func (c *Collector) Wait(timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

func New(store *storage.Store, fetcher Fetcher) *Collector {
	collector := &Collector{store: store, fetcher: fetcher}
	collector.requestDelay.Store(int64(DefaultRequestDelay))
	return collector
}

func (c *Collector) SetRequestDelay(delay time.Duration) {
	if delay < 0 {
		delay = 0
	}
	c.requestDelay.Store(int64(delay))
}

func (c *Collector) RequestDelay() time.Duration {
	return time.Duration(c.requestDelay.Load())
}

func waitDelay(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func Now() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

func (c *Collector) Collecting() bool {
	return c.collecting.Load()
}

func (c *Collector) emit(event Event) {
	if c.OnEvent != nil {
		c.OnEvent(event)
	}
}

func (c *Collector) CollectAll(ctx context.Context) error {
	if !c.mu.TryLock() {
		return ErrBusy
	}
	defer c.mu.Unlock()
	c.wg.Add(1)
	defer c.wg.Done()
	c.collecting.Store(true)
	defer c.collecting.Store(false)

	products, err := c.store.ListProducts(true)
	if err != nil {
		return fmt.Errorf("Не удалось получить список товаров: %w", err)
	}
	total := len(products)
	c.emit(Event{Type: "started", Total: total})
	done := 0
	for index, product := range products {
		if ctx.Err() != nil {
			break
		}
		if index > 0 && !waitDelay(ctx, c.RequestDelay()) {
			break
		}
		done++
		c.collectOne(ctx, product, done, total)
	}
	c.emit(Event{Type: "done", Done: done, Total: total})
	return nil
}

func (c *Collector) CollectProduct(ctx context.Context, id string) (storage.Product, error) {
	if !c.mu.TryLock() {
		return storage.Product{}, ErrBusy
	}
	defer c.mu.Unlock()
	c.wg.Add(1)
	defer c.wg.Done()
	c.collecting.Store(true)
	defer c.collecting.Store(false)

	product, err := c.store.GetProduct(id)
	if err != nil {
		return storage.Product{}, err
	}
	if product.Removed {
		return storage.Product{}, errors.New("Товар снят с отслеживания.")
	}
	c.emit(Event{Type: "started", Total: 1, ProductID: id})
	c.collectOne(ctx, product, 1, 1)
	c.emit(Event{Type: "done", Done: 1, Total: 1})
	return c.store.GetProduct(id)
}

func (c *Collector) collectOne(ctx context.Context, product storage.Product, done, total int) {
	page, fetchErr := c.fetcher.Fetch(ctx, product.URL)
	diagnostic := marketplace.Measure(product.ID, page.Status, page.FinalURL, page.HTML, fetchErr)
	price, status, detail := diagnostic.Price, diagnostic.Status, diagnostic.Detail
	name, imageURL := "", ""
	if fetchErr == "" && page.Status == 200 {
		actual, _, err := marketplace.ParseProduct(page.FinalURL)
		if err == nil && actual == product.ID {
			name = marketplace.ProductName(product.ID, page.HTML)
			imageURL = marketplace.ImageURL(product.ID, page.HTML)
		}
	}
	if err := c.store.SaveSample(product.ID, name, imageURL, price, status, detail, Now()); err != nil {
		status = "Ошибка сохранения замера"
		price = nil
		detail = "Не удалось записать результат в базу данных."
	} else if imageURL != "" && c.OnImage != nil {
		c.OnImage(imageURL)
	}
	c.emit(Event{Type: "result", ProductID: product.ID, Status: status, Price: price, Error: detail, Done: done, Total: total})
}

func (c *Collector) AddProduct(ctx context.Context, rawURL string) (storage.Product, error) {
	c.wg.Add(1)
	defer c.wg.Done()
	key, normalized, err := marketplace.ParseProduct(rawURL)
	if err != nil {
		return storage.Product{}, err
	}
	var page Page
	var fetchErr string
	if key == "" {
		page, fetchErr = c.fetcher.Fetch(ctx, normalized)
		if fetchErr != "" {
			return storage.Product{}, fmt.Errorf("%s. Попробуй полную ссылку на товар.", fetchErr)
		}
		shortKey, shortURL, err := marketplace.ParseProduct(page.FinalURL)
		if err != nil || shortKey == "" || !strings.HasPrefix(shortKey, "ozon:") {
			return storage.Product{}, errors.New("Не удалось раскрыть короткую ссылку Ozon. Нужна полная ссылка.")
		}
		key, normalized = shortKey, shortURL
	} else {
		page, fetchErr = c.fetcher.Fetch(ctx, normalized)
	}
	if err := c.store.AddProduct(key, normalized, marketplace.Marketplace(key), Now()); err != nil {
		return storage.Product{}, fmt.Errorf("Не удалось добавить товар: %w", err)
	}
	diagnostic := marketplace.Measure(key, page.Status, page.FinalURL, page.HTML, fetchErr)
	price, status, detail := diagnostic.Price, diagnostic.Status, diagnostic.Detail
	name, imageURL := "", ""
	if fetchErr == "" && page.Status == 200 {
		if actual, _, err := marketplace.ParseProduct(page.FinalURL); err == nil && actual == key {
			name = marketplace.ProductName(key, page.HTML)
			imageURL = marketplace.ImageURL(key, page.HTML)
		}
	}
	if err := c.store.SaveSample(key, name, imageURL, price, status, detail, Now()); err != nil {
		return storage.Product{}, fmt.Errorf("Не удалось сохранить результат замера: %w", err)
	}
	if imageURL != "" && c.OnImage != nil {
		c.OnImage(imageURL)
	}
	return c.store.GetProduct(key)
}
