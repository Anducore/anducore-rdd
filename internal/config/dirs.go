// Package config centralizes per-user data locations for RDD.
package config

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	dirOnce sync.Once
	dir     string
	dirErr  error
)

// Dir returns (and creates) the per-user RDD data dir:
// Windows %LOCALAPPDATA%\Anducore\RDD, macOS ~/Library/Caches/anducore-rdd,
// Linux ~/.cache/anducore-rdd.
func Dir() (string, error) {
	dirOnce.Do(func() {
		base, err := os.UserCacheDir()
		if err != nil {
			dirErr = err
			return
		}
		dir = filepath.Join(base, "Anducore", "RDD")
		dirErr = os.MkdirAll(dir, 0o700)
	})
	return dir, dirErr
}

// File returns a path inside Dir.
func File(name string) (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, name), nil
}
