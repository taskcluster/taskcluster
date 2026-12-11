//go:build windows

package genericworker

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/perms"
	"golang.org/x/sys/windows"
)

// The generic-worker service may run as Local System or an administrator
// while worker-runner runs as another account, so the config must be
// readable by them too, and nobody else.
func assertConfigPrivate(t *testing.T, configPath string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(configPath, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	require.Equal(t, perms.SERVICE_SDDL, sd.String())
}
