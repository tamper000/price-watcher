package collector

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMoliFetcherUsesPersistentProfileAndWBFlags(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	argsFile := filepath.Join(dir, "args.txt")
	script := `#!/bin/sh
printf '%s\n' "$@" > "$ARGS_FILE"
printf '%s' '{"status":200,"final_url":"https://www.wildberries.ru/catalog/555/detail.aspx","html":"<div data-testid=\"product-price-final\">500 ₽</div>"}'
`
	if err := os.WriteFile(filepath.Join(binDir, "moli"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ARGS_FILE", argsFile)

	fetcher := &MoliFetcher{Timeout: 5 * time.Second}
	page, errMsg := fetcher.Fetch(context.Background(), "https://www.wildberries.ru/catalog/555/detail.aspx")
	if errMsg != "" {
		t.Fatalf("Fetch error: %s", errMsg)
	}
	if page.Status != 200 || !strings.Contains(page.HTML, "500") {
		t.Fatalf("unexpected page: %+v", page)
	}
	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := string(argsData)
	for _, expected := range []string{"--profile-dir", "--cookie-jar", "--dump", "json", "--wait", "domcontentloaded", "--document-start-script", "--delay-ms", "3000", "--timeout-ms", "30000", "wildberries.ru"} {
		if !strings.Contains(args, expected) {
			t.Errorf("moli args missing %q:\n%s", expected, args)
		}
	}
	paths := filepath.Join(dir, "xdg", "price-watcher")
	info, err := os.Stat(filepath.Join(paths, "moli-profile"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("profile dir mode = %o, want 700", info.Mode().Perm())
	}
	lockInfo, err := os.Stat(filepath.Join(paths, "moli.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if lockInfo.Mode().Perm() != 0o600 {
		t.Errorf("lock mode = %o, want 600", lockInfo.Mode().Perm())
	}
}

func TestMoliFetcherHandlesTimeoutAndMissingBinary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":/usr/bin:/bin")
	fetcher := &MoliFetcher{Timeout: time.Second}
	if _, errMsg := fetcher.Fetch(context.Background(), "https://www.ozon.ru/product/x-1/"); errMsg != "Команда moli недоступна" {
		t.Errorf("missing binary message = %q", errMsg)
	}
	script := "#!/bin/sh\nsleep 1\n"
	if err := os.WriteFile(filepath.Join(binDir, "moli"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	fetcher.Timeout = 200 * time.Millisecond
	if _, errMsg := fetcher.Fetch(context.Background(), "https://www.ozon.ru/product/x-1/"); errMsg != "Тайм-аут Moli" {
		t.Errorf("timeout message = %q", errMsg)
	}
}
