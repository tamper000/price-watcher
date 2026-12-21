package cookies

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type Paths struct {
	DataDir    string
	ProfileDir string
	CookieFile string
	LockFile   string
}

func Resolve() (Paths, error) {
	root := os.Getenv("XDG_DATA_HOME")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		root = filepath.Join(home, ".local", "share")
	}
	dataDir := filepath.Join(root, "price-watcher")
	return Paths{
		DataDir:    dataDir,
		ProfileDir: filepath.Join(dataDir, "moli-profile"),
		CookieFile: filepath.Join(dataDir, "moli-cookies.txt"),
		LockFile:   filepath.Join(dataDir, "moli.lock"),
	}, nil
}

func (p Paths) Prepare() error {
	if err := os.MkdirAll(p.DataDir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(p.DataDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(p.ProfileDir, 0o700); err != nil {
		return err
	}
	return os.Chmod(p.ProfileDir, 0o700)
}

type Lock struct {
	file *os.File
}

func (p Paths) Lock() (*Lock, error) {
	fd, err := os.OpenFile(p.LockFile, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := fd.Chmod(0o600); err != nil {
		fd.Close()
		return nil, err
	}
	if err := syscall.Flock(int(fd.Fd()), syscall.LOCK_EX); err != nil {
		fd.Close()
		return nil, err
	}
	return &Lock{file: fd}, nil
}

func (l *Lock) Unlock() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
}

// Import replaces Moli's cookie file with a user-provided Netscape cookie export.
func Import(source string) error {
	paths, err := Resolve()
	if err != nil {
		return err
	}
	if err := paths.Prepare(); err != nil {
		return errors.New("Не удалось подготовить постоянный профиль Moli и cookies")
	}
	sourcePath, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	if info, err := os.Stat(sourcePath); err != nil || info.IsDir() {
		return errors.New("Cookie-файл не найден.")
	}
	cookieAbs, _ := filepath.Abs(paths.CookieFile)
	if sourcePath == cookieAbs {
		return errors.New("Выбери экспорт cookie-файла, а не текущий файл Moli.")
	}
	contents, err := os.ReadFile(sourcePath)
	if err != nil {
		return errors.New("Не удалось прочитать cookie-файл.")
	}
	if len(trimSpace(contents)) == 0 {
		return errors.New("Cookie-файл пустой.")
	}
	lock, err := paths.Lock()
	if err != nil {
		return fmt.Errorf("Не удалось заблокировать cookie-файл: %w", err)
	}
	defer lock.Unlock()
	temporary, err := os.CreateTemp(paths.DataDir, ".cookies-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() {
		if temporaryPath != "" {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(contents); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, paths.CookieFile); err != nil {
		return err
	}
	temporaryPath = ""
	return os.Chmod(paths.CookieFile, 0o600)
}

func trimSpace(data []byte) []byte {
	start, end := 0, len(data)
	for start < end && (data[start] == ' ' || data[start] == '\n' || data[start] == '\r' || data[start] == '\t') {
		start++
	}
	for end > start && (data[end-1] == ' ' || data[end-1] == '\n' || data[end-1] == '\r' || data[end-1] == '\t') {
		end--
	}
	return data[start:end]
}
