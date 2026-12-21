package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"price-watcher/internal/marketplace"
	"price-watcher/migrations"
)

type Store struct {
	db   *sql.DB
	path string
}

func DefaultDBPath() string {
	if path := os.Getenv("PRICE_WATCHER_DB"); path != "" {
		return path
	}
	var candidates []string
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "prices.sqlite3"))
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(dir, "prices.sqlite3"), filepath.Join(dir, "..", "..", "prices.sqlite3"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, "price-watcher", "prices.sqlite3"))
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "prices.sqlite3"
}

func Open(path string) (*Store, error) {
	path = filepath.Clean(path)
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("Не удалось создать каталог базы данных: %w", err)
		}
	}
	existed := false
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		existed = true
	}
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	needsMigration, err := migrationNeeded(db)
	if err != nil {
		db.Close()
		return nil, err
	}
	if needsMigration && existed {
		db.Close()
		if err := backupDatabase(path); err != nil {
			return nil, fmt.Errorf("Не удалось сделать резервную копию базы перед миграцией: %w", err)
		}
		db, err = openSQLite(path)
		if err != nil {
			return nil, err
		}
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

func openSQLite(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (s *Store) Path() string { return s.path }

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func migrationNeeded(db *sql.DB) (bool, error) {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return false, err
	}
	if version < migrations.CurrentVersion {
		return true, nil
	}
	columns, err := tableColumns(db, "products")
	if err != nil {
		return false, err
	}
	for _, column := range []string{"marketplace", "image_url", "created_at"} {
		if !columns[column] {
			return true, nil
		}
	}
	sampleColumns, err := tableColumns(db, "samples")
	if err != nil {
		return false, err
	}
	return !sampleColumns["detail"], nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(migrations.Initial); err != nil {
		return fmt.Errorf("Ошибка миграции базы: %w", err)
	}
	columns, err := tableColumnsTx(tx, "products")
	if err != nil {
		return err
	}
	alters := []struct {
		name string
		sql  string
	}{
		{"marketplace", "ALTER TABLE products ADD COLUMN marketplace TEXT NOT NULL DEFAULT ''"},
		{"image_url", "ALTER TABLE products ADD COLUMN image_url TEXT NOT NULL DEFAULT ''"},
		{"created_at", "ALTER TABLE products ADD COLUMN created_at REAL"},
	}
	for _, alter := range alters {
		if !columns[alter.name] {
			if _, err := tx.Exec(alter.sql); err != nil {
				return fmt.Errorf("Ошибка миграции базы: %w", err)
			}
		}
	}
	if _, err := tx.Exec(`UPDATE products SET marketplace = CASE
		WHEN marketplace != '' THEN marketplace
		WHEN id LIKE 'ozon:%' THEN 'ozon'
		WHEN id LIKE 'wb:%' THEN 'wb'
		ELSE '' END`); err != nil {
		return err
	}
	sampleColumns, err := tableColumnsTx(tx, "samples")
	if err != nil {
		return err
	}
	if !sampleColumns["detail"] {
		if _, err := tx.Exec(migrations.SampleDetail); err != nil {
			return fmt.Errorf("Ошибка миграции базы: %w", err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", migrations.CurrentVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

type queryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	return tableColumnsQ(db, table)
}

func tableColumnsTx(tx *sql.Tx, table string) (map[string]bool, error) {
	return tableColumnsQ(tx, table)
}

func tableColumnsQ(q queryer, table string) (map[string]bool, error) {
	rows, err := q.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, kind string
		var notNull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}

func backupDatabase(path string) error {
	backupRoot := os.Getenv("XDG_DATA_HOME")
	if backupRoot == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		backupRoot = filepath.Join(home, ".local", "share")
	}
	backupDir := filepath.Join(backupRoot, "price-watcher", "backups")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(backupDir, 0o700)
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	target := filepath.Join(backupDir, fmt.Sprintf("%s-%s.sqlite3", base, time.Now().Format("20060102-150405")))
	source, err := os.Open(path)
	if err != nil {
		return err
	}
	defer source.Close()
	dest, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := dest.ReadFrom(source); err != nil {
		dest.Close()
		os.Remove(target)
		return err
	}
	if err := dest.Close(); err != nil {
		return err
	}
	return os.Chmod(target, 0o600)
}

func (s *Store) AddProduct(id, url, market string, now float64) error {
	if market == "" {
		market = marketplace.Marketplace(id)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO products (id, url, name, marketplace, image_url, created_at)
		VALUES (?, ?, '', ?, '', ?)
		ON CONFLICT(id) DO UPDATE SET
			url = excluded.url,
			marketplace = CASE WHEN products.marketplace = '' THEN excluded.marketplace ELSE products.marketplace END,
			created_at = COALESCE(products.created_at, excluded.created_at)`,
		id, url, market, now); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM removed_products WHERE id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveSample(id, name, imageURL string, price *int64, status, detail string, ts float64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if name != "" {
		if _, err := tx.Exec("UPDATE products SET name = ? WHERE id = ?", name, id); err != nil {
			return err
		}
	}
	if imageURL != "" {
		if _, err := tx.Exec("UPDATE products SET image_url = ? WHERE id = ?", imageURL, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT INTO samples (product, time, price, status, detail) VALUES (?, ?, ?, ?, ?)", id, ts, price, status, detail); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RecordManual(id string, cents int64, ts float64) error {
	if _, err := s.GetProduct(id); err != nil {
		return err
	}
	price := cents
	return s.SaveSample(id, "", "", &price, "manual", "", ts)
}

func (s *Store) RemoveProduct(id string) error {
	if _, err := s.GetProduct(id); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT OR IGNORE INTO removed_products (id) VALUES (?)", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetProduct(id string) (Product, error) {
	rows, err := s.db.Query(`SELECT p.id, p.url, p.name, p.marketplace, p.image_url,
		EXISTS(SELECT 1 FROM removed_products r WHERE r.id = p.id)
		FROM products p WHERE p.id = ?`, id)
	if err != nil {
		return Product{}, err
	}
	products, err := scanProducts(rows)
	if err != nil {
		return Product{}, err
	}
	if len(products) == 0 {
		return Product{}, errors.New("Товар не найден.")
	}
	if err := s.fillStats(&products[0]); err != nil {
		return Product{}, err
	}
	return products[0], nil
}

func (s *Store) ListProducts(activeOnly bool) ([]Product, error) {
	rows, err := s.db.Query(`SELECT p.id, p.url, p.name, p.marketplace, p.image_url,
		EXISTS(SELECT 1 FROM removed_products r WHERE r.id = p.id)
		FROM products p ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	products, err := scanProducts(rows)
	if err != nil {
		return nil, err
	}
	result := make([]Product, 0, len(products))
	for _, product := range products {
		if activeOnly && product.Removed {
			continue
		}
		if err := s.fillStats(&product); err != nil {
			return nil, err
		}
		result = append(result, product)
	}
	return result, nil
}

func scanProducts(rows *sql.Rows) ([]Product, error) {
	defer rows.Close()
	var products []Product
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.URL, &p.Name, &p.Marketplace, &p.ImageURL, &p.Removed); err != nil {
			return nil, err
		}
		if p.Marketplace == "" {
			p.Marketplace = marketplace.Marketplace(p.ID)
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

func (s *Store) fillStats(product *Product) error {
	var sampleRows *sql.Rows
	sampleRows, err := s.db.Query(`SELECT time, price, status, detail FROM samples
		WHERE product = ? ORDER BY time ASC, rowid ASC`, product.ID)
	if err != nil {
		return err
	}
	var successes []Price
	for sampleRows.Next() {
		var ts float64
		var price sql.NullInt64
		var status, detail string
		if err := sampleRows.Scan(&ts, &price, &status, &detail); err != nil {
			sampleRows.Close()
			return err
		}
		checked := ts
		product.LastChecked = &checked
		product.LastStatus = status
		product.LastDetail = detail
		if price.Valid {
			successes = append(successes, Price{Cents: price.Int64, Time: ts})
		}
	}
	if err := sampleRows.Err(); err != nil {
		sampleRows.Close()
		return err
	}
	sampleRows.Close()
	if len(successes) > 0 {
		current := successes[len(successes)-1]
		product.Current = &current
		minimum := successes[0]
		for _, candidate := range successes[1:] {
			if candidate.Cents < minimum.Cents {
				minimum = candidate
			}
		}
		product.Minimum = &minimum
		if len(successes) > 1 {
			previous := successes[len(successes)-2]
			product.Previous = &previous
		}
	}
	return nil
}

func (s *Store) GetSamples(id, rangeKey string, now float64) ([]Sample, error) {
	if _, err := s.GetProduct(id); err != nil {
		return nil, err
	}
	var cutoff float64
	switch rangeKey {
	case "30d":
		cutoff = now - 30*86400
	case "90d":
		cutoff = now - 90*86400
	case "1y":
		cutoff = now - 365*86400
	}
	rows, err := s.db.Query(`SELECT time, price, status, detail FROM samples
		WHERE product = ? AND time >= ? ORDER BY time ASC, rowid ASC`, id, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	samples := []Sample{}
	for rows.Next() {
		var sample Sample
		var price sql.NullInt64
		if err := rows.Scan(&sample.Time, &price, &sample.Status, &sample.Detail); err != nil {
			return nil, err
		}
		if price.Valid {
			value := price.Int64
			sample.Price = &value
		}
		samples = append(samples, sample)
	}
	return samples, rows.Err()
}

func (s *Store) RecentSamples(limit int) ([]Activity, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT s.product, COALESCE(p.name, ''), COALESCE(p.marketplace, ''),
		s.time, s.price, s.status, s.detail
		FROM samples s LEFT JOIN products p ON p.id = s.product
		ORDER BY s.time DESC, s.rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []Activity{}
	for rows.Next() {
		var event Activity
		var price sql.NullInt64
		if err := rows.Scan(&event.ProductID, &event.Name, &event.Marketplace, &event.Time, &price, &event.Status, &event.Detail); err != nil {
			return nil, err
		}
		if event.Marketplace == "" {
			event.Marketplace = marketplace.Marketplace(event.ProductID)
		}
		if price.Valid {
			value := price.Int64
			event.Price = &value
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
