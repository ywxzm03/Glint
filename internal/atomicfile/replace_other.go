//go:build !windows

package atomicfile

import (
	"errors"
	"os"
)

func replaceFile(source, target string) error {
	return os.Rename(source, target)
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil && !errors.Is(err, os.ErrInvalid) {
		return err
	}
	return nil
}
