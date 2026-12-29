//go:build windows

package perms

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func openForReading(t *testing.T, filename string) *os.File {
	t.Helper()
	name, err := windows.UTF16PtrFromString(filename)
	require.NoError(t, err)
	// share everything, so that the file can still be replaced while open
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	require.NoError(t, err)
	return os.NewFile(uintptr(handle), filename)
}

func daclOf(t *testing.T, filename string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(filename, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	return sd.String()
}

func TestCreatePrivateIsPrivateFromCreation(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "file")
	f, err := createPrivate(filename, false)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	require.NoError(t, verifyPrivateToOwner(filename))
}

func TestCreatePrivateForServiceIsPrivateFromCreation(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "file")
	f, err := createPrivate(filename, true)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	require.Equal(t, SERVICE_SDDL, daclOf(t, filename))
}

func TestWritePrivateFileForService(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
	require.NoError(t, WritePrivateFileForService(filename, []byte("new")))
	require.Equal(t, SERVICE_SDDL, daclOf(t, filename))
	content, err := os.ReadFile(filename)
	require.NoError(t, err)
	require.Equal(t, "new", string(content))
}

// openWithoutShareDelete opens filename the way some other programs do, which
// prevents it from being replaced until the handle is closed.
func openWithoutShareDelete(t *testing.T, filename string) windows.Handle {
	t.Helper()
	name, err := windows.UTF16PtrFromString(filename)
	require.NoError(t, err)
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	require.NoError(t, err)
	return handle
}

func TestWriteRetriesWhileFileIsBrieflyInUse(t *testing.T) {
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "file")
			require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
			handle := openWithoutShareDelete(t, filename)
			go func() {
				time.Sleep(300 * time.Millisecond)
				_ = windows.CloseHandle(handle)
			}()

			require.NoError(t, write(filename, []byte("new")))

			content, err := os.ReadFile(filename)
			require.NoError(t, err)
			require.Equal(t, "new", string(content))
		})
	}
}

func TestWriteGivesUpWhileFileStaysInUse(t *testing.T) {
	defer func(delays []time.Duration) { renameRetryDelays = delays }(renameRetryDelays)
	renameRetryDelays = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}

	dir := t.TempDir()
	filename := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
	handle := openWithoutShareDelete(t, filename)
	defer func() { _ = windows.CloseHandle(handle) }()

	require.Error(t, WritePrivateFile(filename, []byte("new")))

	content, err := os.ReadFile(filename)
	require.NoError(t, err)
	require.Equal(t, "old", string(content))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "temporary file left behind")
}

func TestMkdirPrivateForService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dir")
	require.NoError(t, MkdirPrivateForService(path))
	stat, err := os.Lstat(path)
	require.NoError(t, err)
	require.True(t, stat.IsDir())
	si, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	require.Equal(t, SERVICE_SDDL, si.String())
}
