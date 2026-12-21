package collector

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"price-watcher/internal/storage"
)

type fakeResult struct {
	page Page
	err  string
}

type fakeFetcher struct {
	mu      sync.Mutex
	results map[string]fakeResult
	block   chan struct{}
	started chan string
}

func (f *fakeFetcher) Fetch(ctx context.Context, url string) (Page, string) {
	if f.started != nil {
		f.started <- url
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return Page{}, "Сбор отменён"
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	result, ok := f.results[url]
	if !ok {
		return Page{}, "Не удалось загрузить страницу через Moli"
	}
	return result.page, result.err
}

func newTestCollector(t *testing.T, fetcher Fetcher) (*Collector, *storage.Store) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	store, err := storage.Open(filepath.Join(dir, "prices.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return New(store, fetcher), store
}

const ozonURL = "https://www.ozon.ru/product/test-123/"
const ozonHTML = `<meta property="og:image" content="https://cdn.test/img.png"><script type="application/ld+json">{"@type":"Product","name":"Тестовый товар","offers":{"price":"1 200,50","priceCurrency":"RUB"}}</script>`
const wbURL = "https://www.wildberries.ru/catalog/555/detail.aspx"
const wbHTML = `<meta property="og:title" content="Крем"><meta property="og:image" content="https://cdn.test/wb.png"><div data-testid="product-price-final">500 ₽</div>`

func TestCollectAllSuccessAndFailure(t *testing.T) {
	fetcher := &fakeFetcher{results: map[string]fakeResult{
		ozonURL: {page: Page{Status: 200, FinalURL: ozonURL, HTML: ozonHTML}},
		wbURL:   {page: Page{Status: 403, FinalURL: wbURL, HTML: "blocked"}},
	}}
	col, store := newTestCollector(t, fetcher)
	if err := store.AddProduct("ozon:123", ozonURL, "ozon", 1); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProduct("wb:555", wbURL, "wb", 1); err != nil {
		t.Fatal(err)
	}
	if err := col.CollectAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	ozon, err := store.GetProduct("ozon:123")
	if err != nil {
		t.Fatal(err)
	}
	if ozon.Current == nil || ozon.Current.Cents != 120050 || ozon.Name != "Тестовый товар" || ozon.ImageURL != "https://cdn.test/img.png" || ozon.LastStatus != "auto" {
		t.Errorf("ozon = %+v", ozon)
	}
	wb, err := store.GetProduct("wb:555")
	if err != nil {
		t.Fatal(err)
	}
	if wb.Current != nil || wb.LastStatus != "HTTP 403" {
		t.Errorf("wb = %+v", wb)
	}
	// Successful product still recorded even though the other one failed.
	if ozon.Current == nil {
		t.Error("ozon price missing")
	}
}

func TestCollectAllRejectsParallelRun(t *testing.T) {
	block := make(chan struct{})
	started := make(chan string, 4)
	fetcher := &fakeFetcher{
		results: map[string]fakeResult{ozonURL: {page: Page{Status: 200, FinalURL: ozonURL, HTML: ozonHTML}}},
		block:   block,
		started: started,
	}
	col, store := newTestCollector(t, fetcher)
	if err := store.AddProduct("ozon:123", ozonURL, "ozon", 1); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- col.CollectAll(context.Background()) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("collection did not start")
	}
	if !col.Collecting() {
		t.Error("Collecting() should be true")
	}
	if err := col.CollectAll(context.Background()); !errors.Is(err, ErrBusy) {
		t.Errorf("second CollectAll = %v, want ErrBusy", err)
	}
	if _, err := col.CollectProduct(context.Background(), "ozon:123"); !errors.Is(err, ErrBusy) {
		t.Errorf("CollectProduct during collect = %v, want ErrBusy", err)
	}
	close(block)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("collection did not finish")
	}
	if col.Collecting() {
		t.Error("Collecting() should be false after finish")
	}
}

func TestCollectAllStopsOnContextCancel(t *testing.T) {
	var calls int
	fetcher := fetcherFunc(func(ctx context.Context, url string) (Page, string) {
		calls++
		return Page{}, "Сбор отменён"
	})
	col, store := newTestCollector(t, fetcher)
	if err := store.AddProduct("ozon:123", ozonURL, "ozon", 1); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := col.CollectAll(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Errorf("calls after cancel = %d, want 0", calls)
	}
}

type fetcherFunc func(context.Context, string) (Page, string)

func (f fetcherFunc) Fetch(ctx context.Context, url string) (Page, string) { return f(ctx, url) }

func TestAddProductInvalidAndShortLink(t *testing.T) {
	fetcher := &fakeFetcher{results: map[string]fakeResult{
		"https://ozon.ru/t/AbC123": {page: Page{Status: 200, FinalURL: "https://www.ozon.ru/product/test-123/", HTML: ozonHTML}},
	}}
	col, _ := newTestCollector(t, fetcher)
	if _, err := col.AddProduct(context.Background(), "http://ozon.ru/product/1/"); err == nil {
		t.Error("expected invalid url error")
	}
	if _, err := col.AddProduct(context.Background(), "https://example.com/x"); err == nil {
		t.Error("expected unsupported host error")
	}
	if _, err := col.AddProduct(context.Background(), "https://ozon.ru/t/Dead"); err == nil {
		t.Error("expected short link fetch error")
	}
	product, err := col.AddProduct(context.Background(), "https://ozon.ru/t/AbC123")
	if err != nil {
		t.Fatalf("short link add: %v", err)
	}
	if product.ID != "ozon:123" || product.URL != "https://www.ozon.ru/product/test-123/" || product.Current == nil || product.Current.Cents != 120050 {
		t.Errorf("short product = %+v", product)
	}
}

func TestAddProductUnresolvedShortLink(t *testing.T) {
	fetcher := &fakeFetcher{results: map[string]fakeResult{
		"https://ozon.ru/t/AbC123": {page: Page{Status: 200, FinalURL: "https://www.ozon.ru/category/x/", HTML: ""}},
	}}
	col, _ := newTestCollector(t, fetcher)
	if _, err := col.AddProduct(context.Background(), "https://ozon.ru/t/AbC123"); err == nil {
		t.Error("expected unresolved short link error")
	}
}

func TestRecordManual(t *testing.T) {
	fetcher := &fakeFetcher{results: map[string]fakeResult{}}
	_, store := newTestCollector(t, fetcher)
	if err := store.AddProduct("wb:555", wbURL, "wb", 1); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordManual("wb:555", 55000, 10); err != nil {
		t.Fatal(err)
	}
	product, err := store.GetProduct("wb:555")
	if err != nil {
		t.Fatal(err)
	}
	if product.Current == nil || product.Current.Cents != 55000 || product.LastStatus != "manual" {
		t.Errorf("manual product = %+v", product)
	}
}
