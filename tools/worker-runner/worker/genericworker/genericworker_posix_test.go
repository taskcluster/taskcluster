//go:build linux || darwin || freebsd

package genericworker

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/perms"
)

func assertConfigPrivate(t *testing.T, configPath string) {
	t.Helper()
	_, err := perms.ReadPrivateFile(configPath)
	require.NoError(t, err)
}
