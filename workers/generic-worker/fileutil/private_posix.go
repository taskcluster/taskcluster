//go:build darwin || linux || freebsd

package fileutil

import (
	"os"
	"syscall"
)

// createPrivate creates a new file at path with mode 0600, failing if
// anything already exists there.
func createPrivate(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
}
