package imagecache

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"price-watcher/internal/cookies"
)

const (
	maxSide  = 360
	maxBody  = 12 << 20
	jpegQual = 82
)

// Cache stores downloaded, downscaled JPEG thumbnails on disk keyed by source URL.
type Cache struct {
	dir    string
	client *http.Client
}

func New() (*Cache, error) {
	paths, err := cookies.Resolve()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(paths.DataDir, "image-cache")
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	return &Cache{dir: dir, client: &http.Client{Timeout: 15 * time.Second}}, nil
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

func (c *Cache) path(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:16])+".jpg")
}

// Ensure downloads and caches the image, ignoring errors so collection is not blocked.
func (c *Cache) Ensure(rawURL string) {
	_, _ = c.Get(rawURL)
}

func (c *Cache) Get(rawURL string) ([]byte, error) {
	if rawURL == "" {
		return nil, errors.New("Пустой URL изображения.")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("Некорректный URL изображения.")
	}
	if err := ensureDir(c.dir); err != nil {
		return nil, err
	}
	target := c.path(rawURL)
	if data, err := os.ReadFile(target); err == nil && len(data) > 0 {
		return data, nil
	}

	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36")
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp,image/*;q=0.8")
	switch {
	case strings.Contains(parsed.Host, "ozon.ru"):
		req.Header.Set("Referer", "https://www.ozon.ru/")
	case strings.Contains(parsed.Host, "wildberries.ru") || strings.Contains(parsed.Host, "wbbasket.ru"):
		req.Header.Set("Referer", "https://www.wildberries.ru/")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, errors.New("Не удалось загрузить изображение.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("Сервер изображений вернул ошибку.")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return nil, errors.New("Не удалось прочитать изображение.")
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("Формат изображения не поддерживается.")
	}
	thumb, err := encodeThumbnail(img)
	if err != nil {
		return nil, err
	}
	if err := writeAtomic(target, thumb); err != nil {
		return nil, err
	}
	return thumb, nil
}

func (c *Cache) DataURL(rawURL string) (string, error) {
	data, err := c.Get(rawURL)
	if err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data), nil
}

func encodeThumbnail(src image.Image) ([]byte, error) {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, errors.New("Пустое изображение.")
	}
	scale := math.Min(1, float64(maxSide)/float64(max(width, height)))
	dstW := max(1, int(math.Round(float64(width)*scale)))
	dstH := max(1, int(math.Round(float64(height)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	if scale < 1 {
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, xdraw.Over, nil)
	} else {
		draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Over)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: jpegQual}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeAtomic(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, target)
}
