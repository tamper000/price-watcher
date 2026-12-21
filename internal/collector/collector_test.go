package collector

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"price-watcher/internal/marketplace"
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
	col := New(store, fetcher)
	col.SetRequestDelay(0)
	return col, store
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

func TestCollectAllDelayBetweenRequests(t *testing.T) {
	delay := 120 * time.Millisecond
	var calls atomic.Int32
	var mu sync.Mutex
	var times []time.Time
	fetcher := fetcherFunc(func(ctx context.Context, url string) (Page, string) {
		calls.Add(1)
		mu.Lock()
		times = append(times, time.Now())
		mu.Unlock()
		html := `<script type="application/ld+json">{"@type":"Product","name":"Товар","offers":{"price":"600","priceCurrency":"RUB"}}</script>`
		return Page{Status: 200, FinalURL: url, HTML: html}, ""
	})
	col, store := newTestCollector(t, fetcher)
	for _, id := range []string{"1", "2", "3"} {
		if err := store.AddProduct("ozon:"+id, "https://www.ozon.ru/product/item-"+id+"/", "ozon", 1); err != nil {
			t.Fatal(err)
		}
	}
	col.SetRequestDelay(delay)
	started := time.Now()
	if err := col.CollectAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(times) != 3 {
		t.Fatalf("calls = %d, want 3", len(times))
	}
	if first := times[0].Sub(started); first >= delay/2 {
		t.Errorf("delay applied before first request: %v", first)
	}
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < delay-10*time.Millisecond {
			t.Errorf("gap %d = %v, want at least %v", i, gap, delay)
		}
	}
	if col.RequestDelay() != delay {
		t.Errorf("RequestDelay = %v", col.RequestDelay())
	}
}

func TestCollectAllCancelDuringDelay(t *testing.T) {
	var calls atomic.Int32
	started := make(chan string, 4)
	fetcher := fetcherFunc(func(ctx context.Context, url string) (Page, string) {
		calls.Add(1)
		started <- url
		html := `<script type="application/ld+json">{"@type":"Product","name":"Товар","offers":{"price":"600","priceCurrency":"RUB"}}</script>`
		return Page{Status: 200, FinalURL: url, HTML: html}, ""
	})
	col, store := newTestCollector(t, fetcher)
	for _, id := range []string{"1", "2"} {
		if err := store.AddProduct("ozon:"+id, "https://www.ozon.ru/product/item-"+id+"/", "ozon", 1); err != nil {
			t.Fatal(err)
		}
	}
	col.SetRequestDelay(5 * time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- col.CollectAll(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first request did not start")
	}
	time.Sleep(30 * time.Millisecond)
	cancelStart := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("CollectAll did not stop during delay")
	}
	if elapsed := time.Since(cancelStart); elapsed > 500*time.Millisecond {
		t.Errorf("cancellation took %v", elapsed)
	}
	if calls.Load() != 1 {
		t.Errorf("calls after cancellation = %d, want 1", calls.Load())
	}
}

func TestCollectAllDiagnostics(t *testing.T) {
	productURL := func(id string) string { return "https://www.ozon.ru/product/item-" + id + "/" }
	ozonPage := func(html string) Page { return Page{Status: 200, FinalURL: productURL("x"), HTML: html} }
	_ = ozonPage
	priceHTML := `<script type="application/ld+json">{"@type":"Product","name":"Товар","offers":{"price":"600","priceCurrency":"RUB"}}</script>`
	fetcher := &fakeFetcher{results: map[string]fakeResult{
		productURL("1"): {err: marketplace.FetchErrorTimeout},
		productURL("2"): {page: Page{Status: 403, FinalURL: productURL("2"), HTML: "blocked"}},
		productURL("3"): {page: Page{Status: 200, FinalURL: productURL("3"), HTML: "<html>captcha-secret-token</html>"}},
		productURL("4"): {page: Page{Status: 200, FinalURL: productURL("4"), HTML: "<html>новая вёрстка без цены</html>"}},
		productURL("5"): {err: marketplace.FetchErrorLoad},
		productURL("6"): {page: Page{Status: 200, FinalURL: productURL("6"), HTML: priceHTML}},
	}}
	col, store := newTestCollector(t, fetcher)
	col.SetRequestDelay(0)
	for _, id := range []string{"1", "2", "3", "4", "5", "6"} {
		if err := store.AddProduct("ozon:"+id, productURL(id), "ozon", 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := col.CollectAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		id        string
		status    string
		detail    string
		notDetail string
		hasPrice  bool
	}{
		{"1", "Тайм-аут Moli", "не дождался", "", false},
		{"2", "HTTP 403", "", "", false},
		{"3", "Возможна проверка сайта", "Это лишь предположение", "secret-token", false},
		{"4", "Обычная цена не распознана", "известной разметке", "капча", false},
		{"5", "Ошибка загрузки страницы", "Не удалось загрузить страницу через Moli", "", false},
		{"6", "auto", "", "", true},
	}
	for _, check := range checks {
		product, err := store.GetProduct("ozon:" + check.id)
		if err != nil {
			t.Fatal(err)
		}
		if product.LastStatus != check.status {
			t.Errorf("%s status = %q, want %q", check.id, product.LastStatus, check.status)
		}
		if check.detail != "" && !strings.Contains(product.LastDetail, check.detail) {
			t.Errorf("%s detail = %q, want contains %q", check.id, product.LastDetail, check.detail)
		}
		if check.notDetail != "" && strings.Contains(product.LastDetail, check.notDetail) {
			t.Errorf("%s detail = %q, must not contain %q", check.id, product.LastDetail, check.notDetail)
		}
		if check.hasPrice != (product.Current != nil) {
			t.Errorf("%s current = %+v, hasPrice=%v", check.id, product.Current, check.hasPrice)
		}
	}
}
