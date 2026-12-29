//go:build linux || darwin

package perms

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"syscall"
)

// Make a private file that is only readable by the current user.
func WritePrivateFile(filename string, content []byte) error {
	if filename == "" {
		// regression check for
		// https://bugzilla.mozilla.org/show_bug.cgi?id=1594353
		panic("empty filename passed to WritePrivateFile")
	}

	if err := replaceWithPrivateFile(filename, bytes.NewReader(content), false); err != nil {
		return err
	}

	return verifyPrivateToOwner(filename)
}

// Read a file, first verifying that it is a regular file (not a symlink or
// FIFO) that can only be read by the current user. The file is opened
// without following a symlink or blocking on a FIFO, and checked through the
// open descriptor, so it can't be swapped between the check and the read.
func ReadPrivateFile(filename string) ([]byte, error) {
	// check before opening, for clear errors (opening an owner-unreadable
	// file would just fail with "permission denied") ...
	if err := verifyPrivateToOwner(filename); err != nil {
		return []byte{}, err
	}
	// ... and again through the descriptor, in case the file was swapped
	f, err := os.OpenFile(filename, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return []byte{}, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return []byte{}, err
	}
	if err := checkPrivateToOwner(filename, stat); err != nil {
		return []byte{}, err
	}
	return io.ReadAll(f)
}

// verifyPrivateToOwner verifies that the given file can only be read by the
// file's owner, returning an error if this is not the case, or cannot be
// determined.  Returns an error satisfying os.IsNotExist when the file does
// not exist.
func verifyPrivateToOwner(filename string) error {
	stat, err := os.Lstat(filename)
	if err != nil {
		return err
	}
	return checkPrivateToOwner(filename, stat)
}

// checkPrivateToOwner checks that stat describes a regular file owned by the
// current user that only its owner can access. A file is considered private
// if no group or other permission bits are set AND the owner-read bit is set
// (e.g. 0400, 0500, 0600, 0700); operators who deliberately tighten
// permissions beyond 0600 should not be forced to loosen them, but an
// owner-unreadable config (e.g. 0200) is treated as a provisioning error
// because worker-runner must be able to read the file.
func checkPrivateToOwner(filename string, stat os.FileInfo) error {
	if !stat.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file (mode %v)", filename, stat.Mode())
	}

	uid := int(stat.Sys().(*syscall.Stat_t).Uid)
	if uid != os.Getuid() {
		return fmt.Errorf("%s has incorrect owner id %d", filename, uid)
	}
	// (note: we don't check gid since the group has no permission to the file)

	perm := stat.Mode().Perm()
	if perm&0o077 != 0 {
		return fmt.Errorf("%s has mode %#o; must not be group- or other-accessible", filename, perm)
	}
	if perm&0o400 == 0 {
		return fmt.Errorf("%s has mode %#o; owner-read bit must be set", filename, perm)
	}
	return nil
}
