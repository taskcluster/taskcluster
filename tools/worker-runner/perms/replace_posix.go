//go:build linux || darwin || freebsd

package perms

import (
	"io"
	"os"
	"syscall"
)

// WritePrivateFileForService is the same as WritePrivateFile on posix, where
// root can access any file.
func WritePrivateFileForService(filename string, content []byte) error {
	return WritePrivateFile(filename, content)
}

// CopyToPrivateFileForService is like WritePrivateFileForService, but writes
// everything read from content, without holding it all in memory.
func CopyToPrivateFileForService(filename string, content io.Reader) error {
	if err := replaceWithPrivateFile(filename, content, false); err != nil {
		return err
	}
	return verifyPrivateToOwner(filename)
}

// MkdirPrivateForService creates a new directory with mode 0700, failing if
// anything already exists at path.
func MkdirPrivateForService(path string) error {
	return os.Mkdir(path, 0700)
}

// createPrivate creates a new file with mode 0600, failing if anything already
// exists at filename.
func createPrivate(filename string, _ bool) (*os.File, error) {
	return os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
}

// isTransientRenameError is always false on posix, where a file can be
// replaced whatever else has it open.
func isTransientRenameError(error) bool {
	return false
}
