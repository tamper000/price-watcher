package cookies

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportCookiesPermissionsAndValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	source := filepath.Join(dir, "cookies.txt")
	if err := os.WriteFile(source, []byte("# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tFALSE\t0\tsid\tvalue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(source); err != nil {
		t.Fatalf("Import: %v", err)
	}
	paths, err := Resolve()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(paths.CookieFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("cookie mode = %o, want 600", info.Mode().Perm())
	}
	dataDirInfo, _ := os.Stat(paths.DataDir)
	if dataDirInfo.Mode().Perm() != 0o700 {
		t.Errorf("data dir mode = %o, want 700", dataDirInfo.Mode().Perm())
	}
	// Importing current file must fail.
	if err := Import(paths.CookieFile); err == nil {
		t.Error("expected error importing current cookie file")
	}
	empty := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(empty, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(empty); err == nil {
		t.Error("expected error for empty cookie file")
	}
	if err := Import(filepath.Join(dir, "missing.txt")); err == nil {
		t.Error("expected error for missing cookie file")
	}
	entries, _ := os.ReadDir(paths.DataDir)
	for _, entry := range entries {
		if len(entry.Name()) > 9 && entry.Name()[:9] == ".cookies-" {
			t.Errorf("temporary cookie file left behind: %s", entry.Name())
		}
	}
}
