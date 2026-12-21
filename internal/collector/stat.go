package collector

import "os"

func statFile(path string) (os.FileInfo, error) {
	return os.Stat(path)
}

func chmodFile(path string, mode os.FileMode) error {
	return os.Chmod(path, mode)
}
