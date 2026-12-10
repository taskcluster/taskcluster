//go:build darwin || linux

package main

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// writePrivateFile writes data to a new file at path that only its owner can
// access. If replace is true, an existing file is deleted first (rather than
// truncated, which would keep its permissions, owner and hard links).
// O_EXCL means a symlink at path is never followed.
func writePrivateFile(path string, data []byte, replace bool) error {
	if replace {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// mkdirPrivate creates dir, and any missing parents, accessible only by their
// owner. Existing directories are left unchanged.
func mkdirPrivate(dir string) error {
	return os.MkdirAll(dir, 0700)
}
