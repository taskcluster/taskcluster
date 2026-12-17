package trust_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v119/internal/safefs"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/trust"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/trust/trusttest"
)

func writeFile(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte("content"), 0o600))
	trusttest.Restrict(t, path)
}

func requireUntrusted(t *testing.T, err error, path string) {
	t.Helper()
	var e *safefs.UntrustedError
	require.True(t, errors.As(err, &e), "got %v, want an *safefs.UntrustedError", err)
	require.Equal(t, path, e.Path)
}

func TestCheckFile(t *testing.T) {
	d := trusttest.Dir(t)
	f := filepath.Join(d, "file")
	writeFile(t, f)
	require.NoError(t, trust.CheckFile(f))

	trusttest.LetOthersRead(t, f)
	require.NoError(t, trust.CheckFile(f))

	trusttest.LetOthersWrite(t, f)
	requireUntrusted(t, trust.CheckFile(f), f)
}

func TestCheckFileInWritableDir(t *testing.T) {
	d := trusttest.Dir(t)
	sub := filepath.Join(d, "sub")
	require.NoError(t, os.Mkdir(sub, 0o700))
	trusttest.Restrict(t, sub)
	f := filepath.Join(sub, "file")
	writeFile(t, f)
	require.NoError(t, trust.CheckFile(f))

	trusttest.LetOthersWrite(t, sub)
	requireUntrusted(t, trust.CheckFile(f), sub)
	requireUntrusted(t, trust.CheckDir(sub), sub)
}

func TestCheckPrivateFile(t *testing.T) {
	d := trusttest.Dir(t)
	f := filepath.Join(d, "secret")
	writeFile(t, f)
	require.NoError(t, trust.CheckPrivateFile(f))

	trusttest.LetOthersRead(t, f)
	requireUntrusted(t, trust.CheckPrivateFile(f), f)
}

func TestCheckPrivateFileMissing(t *testing.T) {
	d := trusttest.Dir(t)
	err := trust.CheckPrivateFile(filepath.Join(d, "missing"))
	require.True(t, errors.Is(err, fs.ErrNotExist), "got %v", err)
}

func TestRelativePath(t *testing.T) {
	d := trusttest.Dir(t)
	f := filepath.Join(d, "file")
	writeFile(t, f)
	trusttest.LetOthersWrite(t, f)

	cwd, err := os.Getwd()
	require.NoError(t, err)
	rel, err := filepath.Rel(cwd, f)
	require.NoError(t, err)
	requireUntrusted(t, trust.CheckFile(rel), f)
}

func TestCheckProgram(t *testing.T) {
	d := trusttest.Dir(t)
	f := filepath.Join(d, "program.exe")
	writeFile(t, f)
	require.NoError(t, os.Chmod(f, 0o700))
	require.NoError(t, trust.CheckProgram(f))

	trusttest.LetOthersWrite(t, f)
	requireUntrusted(t, trust.CheckProgram(f), f)
}

func TestCheckExecutable(t *testing.T) {
	d := trusttest.Dir(t)
	f := filepath.Join(d, "start-worker.exe")
	writeFile(t, f)
	require.NoError(t, os.Chmod(f, 0o700))
	trusttest.SetExecutable(t, f)
	require.NoError(t, trust.CheckExecutable())

	trusttest.LetOthersWrite(t, d)
	requireUntrusted(t, trust.CheckExecutable(), d)
}

func TestDisabled(t *testing.T) {
	d := trusttest.Dir(t)
	f := filepath.Join(d, "file")
	writeFile(t, f)
	trusttest.LetOthersWrite(t, f)

	trust.Disabled = true
	t.Cleanup(func() { trust.Disabled = false })
	require.NoError(t, trust.CheckFile(f))
	require.NoError(t, trust.CheckPrivateFile(f))
	require.NoError(t, trust.CheckProgram(f))
}

func TestCheckPathList(t *testing.T) {
	d := trusttest.Dir(t)
	sep := string(os.PathListSeparator)
	require.NoError(t, trust.CheckPathList(d+sep+filepath.Join(d, "missing")))

	sub := filepath.Join(d, "sub")
	require.NoError(t, os.Mkdir(sub, 0o700))
	trusttest.Restrict(t, sub)
	trusttest.LetOthersWrite(t, sub)
	requireUntrusted(t, trust.CheckPathList(d+sep+sub), sub)
	requireUntrusted(t, trust.CheckPathList(d+sep+filepath.Join(sub, "missing")), sub)
	require.Error(t, trust.CheckPathList(d+sep+"relative"))
}

func TestCheckPathListDisabled(t *testing.T) {
	require.NoError(t, trust.CheckPathList("relative"))
}
