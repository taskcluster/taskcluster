//go:build darwin || linux

package trust_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/trust"
	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/trust/trusttest"
)

// A program reached through a symlink, like /usr/local/bin/generic-worker
// linking to an install directory, is checked where the link points.
func TestCheckProgramSymlink(t *testing.T) {
	d := trusttest.Dir(t)
	target := filepath.Join(d, "real")
	writeFile(t, target)
	require.NoError(t, os.Chmod(target, 0o700))
	link := filepath.Join(d, "link")
	require.NoError(t, os.Symlink(target, link))
	require.NoError(t, trust.CheckProgram(link))

	trusttest.LetOthersWrite(t, target)
	requireUntrusted(t, trust.CheckProgram(link), target)
}

// A program found on PATH is checked where it was found.
func TestCheckProgramOnPath(t *testing.T) {
	d := trusttest.Dir(t)
	f := filepath.Join(d, "some-worker")
	writeFile(t, f)
	require.NoError(t, os.Chmod(f, 0o700))
	t.Setenv("PATH", d)
	require.NoError(t, trust.CheckProgram("some-worker"))

	trusttest.LetOthersWrite(t, f)
	requireUntrusted(t, trust.CheckProgram("some-worker"), f)
}
