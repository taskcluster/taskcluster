//go:build linux || darwin

package perms

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func makePermsBad(t *testing.T, filename string) {
	t.Helper()
	require.NoError(t, os.Chmod(filename, 0666))
}

// TestReadPrivateFile_AcceptsTighterModes verifies that a file an operator
// has made stricter than 0600 (e.g. 0400) can still be read.
func TestReadPrivateFile_AcceptsTighterModes(t *testing.T) {
	dir := t.TempDir()

	for _, mode := range []os.FileMode{0400, 0500, 0600, 0700} {
		t.Run(mode.String(), func(t *testing.T) {
			filename := filepath.Join(dir, "tightmode-"+mode.String())
			require.NoError(t, os.WriteFile(filename, []byte("secret"), 0600))
			require.NoError(t, os.Chmod(filename, mode))

			content, err := ReadPrivateFile(filename)
			require.NoError(t, err, "ReadPrivateFile should accept mode %v", mode)
			require.Equal(t, []byte("secret"), content)
		})
	}
}

// TestReadPrivateFile_RefusesOwnerUnreadable verifies that a file with no
// group/other bits but also no owner-read bit (e.g. 0200) is rejected by
// verifyPrivateToOwner via ReadPrivateFile. Accepting such a mode would
// mask a provisioning mistake or (under root, where DAC is bypassed) pass
// through and leave the broken mode in place.
func TestReadPrivateFile_RefusesOwnerUnreadable(t *testing.T) {
	dir := t.TempDir()

	// Only modes with no group/other bits are tested here; the loose-perms
	// path is already covered elsewhere. 0200 = write only; 0300 = write +
	// execute; 0100 = execute only.
	for _, mode := range []os.FileMode{0100, 0200, 0300} {
		t.Run(mode.String(), func(t *testing.T) {
			filename := filepath.Join(dir, "unreadable-"+mode.String())
			require.NoError(t, os.WriteFile(filename, []byte("secret"), 0600))
			require.NoError(t, os.Chmod(filename, mode))

			_, err := ReadPrivateFile(filename)
			require.Error(t, err, "ReadPrivateFile must refuse mode %v", mode)
			require.Contains(t, err.Error(), "owner-read bit must be set")
		})
	}
}

// ReadPrivateFile refuses anything but a regular file at the path itself: a
// FIFO would block the read, and a symlink would read some other file.
func TestReadPrivateFile_RefusesNonRegularFiles(t *testing.T) {
	dir := t.TempDir()

	fifo := filepath.Join(dir, "fifo")
	require.NoError(t, unix.Mkfifo(fifo, 0o600))
	_, err := ReadPrivateFile(fifo)
	require.ErrorContains(t, err, "not a regular file")

	target := filepath.Join(dir, "target")
	require.NoError(t, os.WriteFile(target, []byte("secret"), 0o600))
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(target, link))
	_, err = ReadPrivateFile(link)
	require.Error(t, err)
}
