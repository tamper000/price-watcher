package imagecache

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCacheDownloadsScalesAndReusesDisk(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/img.png" {
			http.NotFound(w, r)
			return
		}
		src := image.NewRGBA(image.Rect(0, 0, 1000, 500))
		for y := 0; y < 500; y++ {
			for x := 0; x < 1000; x++ {
				src.Set(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
			}
		}
		_ = png.Encode(w, src)
	}))
	defer server.Close()

	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	cache, err := New()
	if err != nil {
		t.Fatal(err)
	}
	imageURL := server.URL + "/img.png"
	dataURL, err := cache.DataURL(imageURL)
	if err != nil {
		t.Fatalf("DataURL: %v", err)
	}
	if !strings.HasPrefix(dataURL, "data:image/jpeg;base64,") {
		t.Fatalf("unexpected data url prefix: %.40s", dataURL)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 360 || cfg.Height != 180 {
		t.Errorf("thumbnail size = %dx%d, want 360x180", cfg.Width, cfg.Height)
	}
	if len(raw) >= 100_000 {
		t.Errorf("compressed thumbnail is too large: %d bytes", len(raw))
	}
	if _, err := cache.DataURL(imageURL); err != nil {
		t.Fatalf("second DataURL: %v", err)
	}
	if requests.Load() != 1 {
		t.Errorf("server requests = %d, want 1 (disk cache hit)", requests.Load())
	}

	cacheDir := filepath.Join(dir, "xdg", "price-watcher", "image-cache")
	info, err := os.Stat(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("cache dir mode = %o, want 700", info.Mode().Perm())
	}
	fileInfo, err := os.Stat(cache.path(imageURL))
	if err != nil {
		t.Fatal(err)
	}
	if fileInfo.Mode().Perm() != 0o600 {
		t.Errorf("cached file mode = %o, want 600", fileInfo.Mode().Perm())
	}
	entries, _ := os.ReadDir(cacheDir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			t.Errorf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestCacheErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.NotFound(w, r)
		case "/text":
			_, _ = w.Write([]byte("not an image"))
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	cache, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"", "ftp://example.com/a.jpg", "not-a-url"} {
		if _, err := cache.Get(url); err == nil {
			t.Errorf("Get(%q) expected error", url)
		}
	}
	for _, path := range []string{"/missing", "/text"} {
		if _, err := cache.Get(server.URL + path); err == nil {
			t.Errorf("Get(%s) expected error", path)
		}
	}
}
