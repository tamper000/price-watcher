package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func int64Ptr(value int64) *int64 { return &value }

func openTempStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	path := filepath.Join(dir, "prices.sqlite3")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store, path
}

func TestMigrateOldDatabase(t *testing.T) {
	dir := t.TempDir()
	xdg := filepath.Join(dir, "xdg")
	t.Setenv("XDG_DATA_HOME", xdg)
	path := filepath.Join(dir, "prices.sqlite3")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE products (id TEXT PRIMARY KEY, url TEXT NOT NULL, name TEXT NOT NULL DEFAULT '');
		CREATE TABLE removed_products (id TEXT PRIMARY KEY);
		CREATE TABLE samples (product TEXT NOT NULL, time REAL NOT NULL, price INTEGER, status TEXT NOT NULL);
		INSERT INTO products (id, url, name) VALUES ('ozon:1', 'https://www.ozon.ru/product/x-1/', 'Товар');
		INSERT INTO removed_products (id) VALUES ('wb:2');
		INSERT INTO samples VALUES ('ozon:1', 100.5, 60000, 'auto');
	`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open old db: %v", err)
	}
	defer store.Close()

	product, err := store.GetProduct("ozon:1")
	if err != nil {
		t.Fatal(err)
	}
	if product.Name != "Товар" || product.Marketplace != "ozon" || product.Current == nil || product.Current.Cents != 60000 {
		t.Fatalf("unexpected migrated product: %+v", product)
	}
	samples, err := store.GetSamples("ozon:1", "all", 200)
	if err != nil || len(samples) != 1 || *samples[0].Price != 60000 {
		t.Fatalf("samples not preserved: %+v err=%v", samples, err)
	}
	removed, err := store.GetProduct("wb:2")
	if err == nil {
		t.Fatalf("removed_products should not create a product row: %+v", removed)
	}
	var version int
	if err := store.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 2 {
		t.Fatalf("user_version=%d err=%v", version, err)
	}
	columns, err := tableColumns(store.db, "products")
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"marketplace", "image_url", "created_at"} {
		if !columns[column] {
			t.Errorf("missing column %s", column)
		}
	}
	sampleColumns, err := tableColumns(store.db, "samples")
	if err != nil {
		t.Fatal(err)
	}
	if !sampleColumns["detail"] {
		t.Error("missing samples.detail column")
	}
	backups, _ := filepath.Glob(filepath.Join(xdg, "price-watcher", "backups", "*.sqlite3"))
	if len(backups) != 1 {
		t.Errorf("expected one backup, got %v", backups)
	}
}

func TestMigrateV1AddsSampleDetail(t *testing.T) {
	dir := t.TempDir()
	xdg := filepath.Join(dir, "xdg")
	t.Setenv("XDG_DATA_HOME", xdg)
	path := filepath.Join(dir, "prices.sqlite3")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE products (id TEXT PRIMARY KEY, url TEXT NOT NULL, name TEXT NOT NULL DEFAULT '',
			marketplace TEXT NOT NULL DEFAULT '', image_url TEXT NOT NULL DEFAULT '', created_at REAL);
		CREATE TABLE removed_products (id TEXT PRIMARY KEY);
		CREATE TABLE samples (product TEXT NOT NULL, time REAL NOT NULL, price INTEGER, status TEXT NOT NULL);
		INSERT INTO products (id, url, name, marketplace) VALUES ('wb:7', 'https://www.wildberries.ru/catalog/7/detail.aspx', 'Товар', 'wb');
		INSERT INTO samples VALUES ('wb:7', 50.25, NULL, 'Обычная цена не распознана');
		PRAGMA user_version = 1;
	`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open v1 db: %v", err)
	}
	defer store.Close()
	var version int
	if err := store.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 2 {
		t.Fatalf("user_version=%d err=%v", version, err)
	}
	product, err := store.GetProduct("wb:7")
	if err != nil {
		t.Fatal(err)
	}
	if product.LastStatus != "Обычная цена не распознана" || product.LastDetail != "" || product.Current != nil {
		t.Fatalf("migrated product = %+v", product)
	}
	samples, err := store.GetSamples("wb:7", "all", 100)
	if err != nil || len(samples) != 1 || samples[0].Price != nil || samples[0].Detail != "" {
		t.Fatalf("migrated samples = %+v err=%v", samples, err)
	}
	backups, _ := filepath.Glob(filepath.Join(xdg, "price-watcher", "backups", "*.sqlite3"))
	if len(backups) != 1 {
		t.Errorf("expected one backup, got %v", backups)
	}
	if err := store.SaveSample("wb:7", "", "", nil, "Возможна проверка сайта", "Признаки: капча. Это лишь предположение.", 60); err != nil {
		t.Fatal(err)
	}
	samples, _ = store.GetSamples("wb:7", "all", 100)
	if len(samples) != 2 || samples[1].Detail == "" {
		t.Fatalf("new detail not saved: %+v", samples)
	}
}

func TestRemoveAndReactivate(t *testing.T) {
	store, _ := openTempStore(t)
	if err := store.AddProduct("wb:10", "https://www.wildberries.ru/catalog/10/detail.aspx", "wb", 1); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSample("wb:10", "Крем", "https://img/1.png", int64Ptr(50000), "auto", "", 10); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveProduct("wb:10"); err != nil {
		t.Fatal(err)
	}
	active, err := store.ListProducts(true)
	if err != nil || len(active) != 0 {
		t.Fatalf("active after remove = %+v err=%v", active, err)
	}
	removed, err := store.GetProduct("wb:10")
	if err != nil || !removed.Removed || removed.Current == nil {
		t.Fatalf("removed product = %+v err=%v", removed, err)
	}
	if err := store.AddProduct("wb:10", "https://www.wildberries.ru/catalog/10/detail.aspx", "wb", 20); err != nil {
		t.Fatal(err)
	}
	reactivated, err := store.GetProduct("wb:10")
	if err != nil || reactivated.Removed || reactivated.Name != "Крем" || reactivated.ImageURL != "https://img/1.png" {
		t.Fatalf("reactivated = %+v err=%v", reactivated, err)
	}
	samples, _ := store.GetSamples("wb:10", "all", 100)
	if len(samples) != 1 {
		t.Fatalf("history lost: %+v", samples)
	}
	if err := store.RemoveProduct("wb:999"); err == nil {
		t.Error("expected error removing unknown product")
	}
}

func TestStatsCurrentMinimumPrevious(t *testing.T) {
	store, _ := openTempStore(t)
	if err := store.AddProduct("ozon:1", "https://www.ozon.ru/product/x-1/", "ozon", 1); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		price  *int64
		status string
		detail string
		ts     float64
	}{
		{int64Ptr(10000), "auto", "", 10},
		{int64Ptr(8000), "auto", "", 20},
		{nil, "HTTP 403", "", 30},
		{int64Ptr(9000), "manual", "", 40},
		{nil, "Тайм-аут Moli", "Moli не дождался загрузки страницы.", 50},
	}
	for _, step := range steps {
		if err := store.SaveSample("ozon:1", "", "", step.price, step.status, step.detail, step.ts); err != nil {
			t.Fatal(err)
		}
	}
	product, err := store.GetProduct("ozon:1")
	if err != nil {
		t.Fatal(err)
	}
	if product.Current == nil || product.Current.Cents != 9000 || product.Current.Time != 40 {
		t.Errorf("current = %+v", product.Current)
	}
	if product.Previous == nil || product.Previous.Cents != 8000 || product.Previous.Time != 20 {
		t.Errorf("previous = %+v", product.Previous)
	}
	if product.Minimum == nil || product.Minimum.Cents != 8000 || product.Minimum.Time != 20 {
		t.Errorf("minimum = %+v", product.Minimum)
	}
	if product.LastChecked == nil || *product.LastChecked != 50 || product.LastStatus != "Тайм-аут Moli" || product.LastDetail != "Moli не дождался загрузки страницы." {
		t.Errorf("last = %v / %q / %q", product.LastChecked, product.LastStatus, product.LastDetail)
	}
	recent, err := store.RecentSamples(3)
	if err != nil || len(recent) != 3 || recent[0].Time != 50 || recent[0].Detail != "Moli не дождался загрузки страницы." {
		t.Errorf("recent = %+v err=%v", recent, err)
	}
	samples, err := store.GetSamples("ozon:1", "all", 100)
	if err != nil || len(samples) != 5 || samples[4].Detail != "Moli не дождался загрузки страницы." || samples[3].Detail != "" {
		t.Errorf("samples = %+v err=%v", samples, err)
	}
	if err := store.RecordManual("ozon:404", 100, 60); err == nil {
		t.Error("manual record for unknown product should fail")
	}
}

func TestOpenExistingProjectDatabaseCopy(t *testing.T) {
	source := filepath.Join("..", "..", "prices.sqlite3")
	if _, err := os.Stat(source); err != nil {
		t.Skip("project database not present")
	}
	sourceDB, err := sql.Open("sqlite", source)
	if err != nil {
		t.Skipf("cannot read project database: %v", err)
	}
	var productCount, sampleCount, sourceVersion int
	var marketplaceColumns, detailColumns int
	if err := sourceDB.QueryRow("SELECT COUNT(*) FROM products").Scan(&productCount); err != nil {
		sourceDB.Close()
		t.Skip(err)
	}
	if err := sourceDB.QueryRow("SELECT COUNT(*) FROM samples").Scan(&sampleCount); err != nil {
		sourceDB.Close()
		t.Skip(err)
	}
	_ = sourceDB.QueryRow("PRAGMA user_version").Scan(&sourceVersion)
	_ = sourceDB.QueryRow("SELECT COUNT(*) FROM pragma_table_info('products') WHERE name = 'marketplace'").Scan(&marketplaceColumns)
	_ = sourceDB.QueryRow("SELECT COUNT(*) FROM pragma_table_info('samples') WHERE name = 'detail'").Scan(&detailColumns)
	needsMigration := sourceVersion < 2 || marketplaceColumns == 0 || detailColumns == 0
	sourceDB.Close()

	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dir, "prices.sqlite3")
	if err := os.WriteFile(copyPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(copyPath)
	if err != nil {
		t.Fatalf("Open copy: %v", err)
	}
	defer store.Close()
	products, err := store.ListProducts(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != productCount {
		t.Fatalf("products = %d, want %d", len(products), productCount)
	}
	totalSamples := 0
	for _, product := range products {
		samples, err := store.GetSamples(product.ID, "all", 1<<60)
		if err != nil {
			t.Fatalf("samples for %s: %v", product.ID, err)
		}
		totalSamples += len(samples)
	}
	if totalSamples != sampleCount {
		t.Fatalf("samples = %d, want %d", totalSamples, sampleCount)
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "xdg", "price-watcher", "backups", "*.sqlite3"))
	if needsMigration && len(backups) != 1 {
		t.Errorf("backup not created: %v", backups)
	}
	if !needsMigration && len(backups) != 0 {
		t.Errorf("unexpected backup for already migrated db: %v", backups)
	}
}
