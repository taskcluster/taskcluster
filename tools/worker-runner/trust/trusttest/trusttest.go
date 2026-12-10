// Package trusttest helps tests of code that uses the trust package.
package trusttest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/taskcluster/taskcluster/v118/internal/safefs"
	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/trust"
)

// Setup prepares a package's tests: the trust checks are turned off, since
// t.TempDir is world-writable on Linux, and, for tests that turn them on with
// Enable or Dir, they also trust the account running the tests. Call it from
// TestMain.
func Setup() {
	safefs.TrustCurrentUserForTests()
	trust.Disabled = true
}

// Enable turns the trust checks on for the rest of the test.
func Enable(t *testing.T) {
	t.Helper()
	old := trust.Disabled
	trust.Disabled = false
	t.Cleanup(func() { trust.Disabled = old })
}

// Dir returns a new directory that passes trust.CheckDir, and turns the
// checks on for the rest of the test. As in safefs's own tests, it tries
// several places, since in CI the tests may run as root while the checkout
// and $HOME belong to another user, and /tmp is world-writable.
func Dir(t *testing.T) string {
	t.Helper()
	Enable(t)
	bases := []string{os.TempDir()}
	if home, err := os.UserHomeDir(); err == nil {
		bases = append(bases, home)
	}
	if runtime.GOOS != "windows" {
		bases = append(bases, "/var/root", "/root")
	}
	if cwd, err := os.Getwd(); err == nil {
		bases = append(bases, string(filepath.Separator), cwd)
	}
	var problems []string
	for _, base := range bases {
		d, err := os.MkdirTemp(base, "trusted-test-")
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		t.Cleanup(func() { _ = os.RemoveAll(d) })
		Restrict(t, d)
		// EvalSymlinks, e.g. for /var -> /private/var on macOS
		if real, err := filepath.EvalSymlinks(d); err == nil {
			d = real
		}
		if err := trust.CheckDir(d); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		return d
	}
	t.Fatalf("could not create a trusted directory to test in: %v", problems)
	return ""
}

// SetExecutable makes trust.CheckExecutable check path, instead of the test
// binary, for the rest of the test.
func SetExecutable(t *testing.T, path string) {
	t.Helper()
	old := trust.Executable
	trust.Executable = func() (string, error) { return path, nil }
	t.Cleanup(func() { trust.Executable = old })
}
