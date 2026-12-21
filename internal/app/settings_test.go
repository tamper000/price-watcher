package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseLaunchArgs(t *testing.T) {
	startInTray, args := parseLaunchArgs([]string{"--start-in-tray"})
	if !startInTray || len(args) != 0 {
		t.Fatalf("--start-in-tray parsed as startInTray=%v args=%v", startInTray, args)
	}
	for _, input := range [][]string{{}, {"collect"}, {"--start-in-tray", "collect"}} {
		startInTray, args := parseLaunchArgs(input)
		if startInTray || len(args) != len(input) {
			t.Fatalf("%v parsed as startInTray=%v args=%v", input, startInTray, args)
		}
	}
}

func TestSettingsRequestDelayDefaultsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	if got := loadStoredSettings(); got.RequestDelaySeconds != DefaultRequestDelaySeconds {
		t.Fatalf("default delay = %d, want %d", got.RequestDelaySeconds, DefaultRequestDelaySeconds)
	}
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"intervalMinutes":15,"collectOnStart":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := loadStoredSettings()
	if loaded.IntervalMinutes != 15 || !loaded.CollectOnStart || loaded.RequestDelaySeconds != DefaultRequestDelaySeconds {
		t.Fatalf("old settings loaded as %+v", loaded)
	}
	saved := storedSettings{IntervalMinutes: 30, CollectOnStart: true, RequestDelaySeconds: 12}
	if err := validateSettings(saved); err != nil {
		t.Fatal(err)
	}
	if err := saveStoredSettings(saved); err != nil {
		t.Fatal(err)
	}
	if loaded := loadStoredSettings(); loaded != saved {
		t.Fatalf("loaded settings = %+v, want %+v", loaded, saved)
	}
	for _, delay := range []int{0, -1, MaxRequestDelaySeconds + 1} {
		invalid := saved
		invalid.RequestDelaySeconds = delay
		if err := validateSettings(invalid); err == nil {
			t.Errorf("delay %d accepted", delay)
		}
	}
}
