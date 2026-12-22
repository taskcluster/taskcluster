//go:build darwin || linux

package trust_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/trust"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/trust/trusttest"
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

// Every link in a chain is checked, not just where the chain ends: a link
// in a directory others can change could be pointed elsewhere.
func TestCheckProgramSymlinkChain(t *testing.T) {
	d := trusttest.Dir(t)
	target := filepath.Join(d, "real")
	writeFile(t, target)
	require.NoError(t, os.Chmod(target, 0o700))
	sub := filepath.Join(d, "sub")
	require.NoError(t, os.Mkdir(sub, 0o700))
	trusttest.Restrict(t, sub)
	middle := filepath.Join(sub, "middle")
	require.NoError(t, os.Symlink(target, middle))
	first := filepath.Join(d, "first")
	require.NoError(t, os.Symlink(middle, first))
	require.NoError(t, trust.CheckProgram(first))

	trusttest.LetOthersWrite(t, sub)
	requireUntrusted(t, trust.CheckProgram(first), sub)
}

// A relative link is resolved from the directory holding it.
func TestCheckProgramRelativeSymlink(t *testing.T) {
	d := trusttest.Dir(t)
	target := filepath.Join(d, "real")
	writeFile(t, target)
	require.NoError(t, os.Chmod(target, 0o700))
	link := filepath.Join(d, "link")
	require.NoError(t, os.Symlink("real", link))
	require.NoError(t, trust.CheckProgram(link))

	trusttest.LetOthersWrite(t, target)
	requireUntrusted(t, trust.CheckProgram(link), target)
}

// A relative link is resolved from the directory it is really in, as the
// kernel does, even when the path to it goes through a symlinked directory
// (so ".." can't be resolved textually).
func TestCheckProgramRelativeSymlinkThroughSymlinkedDir(t *testing.T) {
	d := trusttest.Dir(t)
	for _, sub := range []string{"real/bin", "real/libexec", "libexec"} {
		require.NoError(t, os.MkdirAll(filepath.Join(d, sub), 0o700))
		trusttest.Restrict(t, filepath.Join(d, sub))
	}
	trusttest.Restrict(t, filepath.Join(d, "real"))
	// d/bin -> real/bin, and d/real/bin/gw -> ../libexec/gw, which runs
	// d/real/libexec/gw, not d/libexec/gw
	require.NoError(t, os.Symlink("real/bin", filepath.Join(d, "bin")))
	require.NoError(t, os.Symlink("../libexec/gw", filepath.Join(d, "real", "bin", "gw")))
	runs := filepath.Join(d, "real", "libexec", "gw")
	decoy := filepath.Join(d, "libexec", "gw")
	for _, f := range []string{runs, decoy} {
		writeFile(t, f)
		require.NoError(t, os.Chmod(f, 0o700))
	}
	require.NoError(t, trust.CheckProgram(filepath.Join(d, "bin", "gw")))

	trusttest.LetOthersWrite(t, runs)
	requireUntrusted(t, trust.CheckProgram(filepath.Join(d, "bin", "gw")), runs)
}
