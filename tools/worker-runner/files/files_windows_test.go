//go:build windows

package files

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/perms"
	"golang.org/x/sys/windows"
)

func requireServiceDACL(t *testing.T, path string) {
	t.Helper()
	// use the extended-length form, so that this works for long paths even
	// where they are not enabled system-wide
	abs, err := filepath.Abs(path)
	require.NoError(t, err)
	si, err := windows.GetNamedSecurityInfo(`\\?\`+abs, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	require.Equal(t, perms.SERVICE_SDDL, si.String(), "DACL of %s", path)
}

func requirePrivateFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.True(t, info.Mode().IsRegular(), "%s is not a regular file", path)
	requireServiceDACL(t, path)
}

func requirePrivateDir(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.True(t, info.IsDir(), "%s is not a directory", path)
	requireServiceDACL(t, path)
}
