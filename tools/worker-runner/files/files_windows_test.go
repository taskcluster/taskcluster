//go:build windows

package files

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/perms"
	"golang.org/x/sys/windows"
)

func requireServiceDACL(t *testing.T, path string) {
	t.Helper()
	si, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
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
