package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"price-watcher/internal/cookies"
)

type Settings struct {
	IntervalMinutes int    `json:"intervalMinutes"`
	CollectOnStart  bool   `json:"collectOnStart"`
	DBPath          string `json:"dbPath"`
	DataDir         string `json:"dataDir"`
}

type storedSettings struct {
	IntervalMinutes int  `json:"intervalMinutes"`
	CollectOnStart  bool `json:"collectOnStart"`
}

func defaultStored() storedSettings {
	return storedSettings{IntervalMinutes: 60}
}

func settingsPath() (string, error) {
	paths, err := cookies.Resolve()
	if err != nil {
		return "", err
	}
	return filepath.Join(paths.DataDir, "settings.json"), nil
}

func loadStoredSettings() storedSettings {
	settings := defaultStored()
	path, err := settingsPath()
	if err != nil {
		return settings
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return settings
	}
	var loaded storedSettings
	if json.Unmarshal(data, &loaded) == nil && loaded.IntervalMinutes >= 1 {
		settings.IntervalMinutes = loaded.IntervalMinutes
		settings.CollectOnStart = loaded.CollectOnStart
	}
	return settings
}

func saveStoredSettings(settings storedSettings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".settings-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func validateSettings(settings storedSettings) error {
	if settings.IntervalMinutes < 1 {
		return errors.New("Интервал сбора должен быть не меньше 1 минуты.")
	}
	if settings.IntervalMinutes > 7*24*60 {
		return errors.New("Интервал сбора слишком большой.")
	}
	return nil
}
