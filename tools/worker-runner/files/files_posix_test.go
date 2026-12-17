//go:build linux || darwin || freebsd

package files

import (
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func init() {
	// make sure that modes come from worker-runner, not the umask
	syscall.Umask(0)
}

func requirePrivateFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.True(t, info.Mode().IsRegular(), "%s is not a regular file", path)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm(), "mode of %s", path)
}

func requirePrivateDir(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.True(t, info.IsDir(), "%s is not a directory", path)
	require.Equal(t, os.FileMode(0700), info.Mode().Perm(), "mode of %s", path)
}
