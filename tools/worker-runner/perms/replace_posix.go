//go:build linux || darwin || freebsd

package perms

import (
	"os"
	"syscall"
)

// WriteFilePrivateToOwnerAndSystem is the same as WritePrivateFile on posix,
// where root can access any file.
func WriteFilePrivateToOwnerAndSystem(filename string, content []byte) error {
	return WritePrivateFile(filename, content)
}

// createPrivate creates a new file with mode 0600, failing if anything already
// exists at filename.
func createPrivate(filename string, _ bool) (*os.File, error) {
	return os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
}
