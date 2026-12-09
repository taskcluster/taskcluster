//go:build windows

package perms

import (
	"os"
	"path/filepath"
	"testing"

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

func TestCreatePrivateAllowingSystemIsPrivateFromCreation(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "file")
	f, err := createPrivate(filename, true)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	require.Equal(t, OWNER_AND_SYSTEM_SDDL, daclOf(t, filename))
}

func TestWriteFilePrivateToOwnerAndSystem(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
	require.NoError(t, WriteFilePrivateToOwnerAndSystem(filename, []byte("new")))
	require.Equal(t, OWNER_AND_SYSTEM_SDDL, daclOf(t, filename))
	content, err := os.ReadFile(filename)
	require.NoError(t, err)
	require.Equal(t, "new", string(content))
}
