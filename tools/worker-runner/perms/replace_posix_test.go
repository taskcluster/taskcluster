//go:build linux || darwin || freebsd

package perms

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func openForReading(t *testing.T, filename string) *os.File {
	t.Helper()
	f, err := os.Open(filename)
	require.NoError(t, err)
	return f
}

// If the file can't be replaced by a new private one, nothing must be written
// into the existing file.
func TestWriteRefusesWhenFileCannotBeReplaced(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write to read-only directories")
	}
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			filename := filepath.Join(dir, "file")
			require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
			require.NoError(t, os.Chmod(filename, 0644))
			require.NoError(t, os.Chmod(dir, 0555))
			defer func() { _ = os.Chmod(dir, 0755) }()

			require.Error(t, write(filename, []byte("new content")))

			content, err := os.ReadFile(filename)
			require.NoError(t, err)
			require.Equal(t, "old", string(content))
		})
	}
}

func TestCreatePrivateIsPrivateFromCreation(t *testing.T) {
	old := syscall.Umask(0)
	defer syscall.Umask(old)
	for _, forService := range []bool{false, true} {
		filename := filepath.Join(t.TempDir(), "file")
		f, err := createPrivate(filename, forService)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		require.NoError(t, verifyPrivateToOwner(filename))
		stat, err := os.Lstat(filename)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0600), stat.Mode().Perm())
	}
}

// The temporary file's name must not depend on the length of filename, so any
// name the filesystem accepts can be written.
func TestWriteLongFilename(t *testing.T) {
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), strings.Repeat("a", 250))
			require.NoError(t, write(filename, []byte("new")))
			content, err := os.ReadFile(filename)
			require.NoError(t, err)
			require.Equal(t, "new", string(content))
		})
	}
}

func TestMkdirPrivateForService(t *testing.T) {
	old := syscall.Umask(0)
	defer syscall.Umask(old)
	path := filepath.Join(t.TempDir(), "dir")
	require.NoError(t, MkdirPrivateForService(path))
	stat, err := os.Lstat(path)
	require.NoError(t, err)
	require.True(t, stat.IsDir())
	require.Equal(t, os.FileMode(0700), stat.Mode().Perm())
}
