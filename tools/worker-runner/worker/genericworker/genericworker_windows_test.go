//go:build windows

package genericworker

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/perms"
	"golang.org/x/sys/windows"
)

// generic-worker may run as LocalSystem while worker-runner runs as another
// account, so the config must be readable by both, and nobody else.
func assertConfigPrivate(t *testing.T, configPath string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(configPath, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	require.Equal(t, perms.OWNER_AND_SYSTEM_SDDL, sd.String())
}
