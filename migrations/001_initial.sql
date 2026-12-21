CREATE TABLE IF NOT EXISTS products (
    id TEXT PRIMARY KEY,
    url TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    marketplace TEXT NOT NULL DEFAULT '',
    image_url TEXT NOT NULL DEFAULT '',
    created_at REAL
);
CREATE TABLE IF NOT EXISTS removed_products (id TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS samples (
    product TEXT NOT NULL,
    time REAL NOT NULL,
    price INTEGER,
    status TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS samples_product_time ON samples(product, time);
