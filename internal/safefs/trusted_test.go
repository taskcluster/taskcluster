package safefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func init() {
	// Lets the tests run as an ordinary user, e.g. on a laptop.
	TrustCurrentUserForTests()
}

// trustedTempDir returns a new directory that passes CheckDir. In CI the tests
// run as root or SYSTEM, while the checkout and $HOME belong to the task user
// and /tmp is world writable, so it tries several places, and fails rather
// than skipping if none of them works.
func trustedTempDir(t *testing.T) string {
	t.Helper()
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
		base, err := filepath.Abs(base)
		if err != nil {
			continue
		}
		d := filepath.Join(base, fmt.Sprintf("trusted-test-%d", time.Now().UnixNano()))
		if err := os.Mkdir(d, 0o700); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		t.Cleanup(func() { _ = os.RemoveAll(d) })
		restrictToTrusted(t, d)
		if err := CheckDir(d); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		return d
	}
	t.Fatalf("Could not create a trusted directory to test in: %v", problems)
	return ""
}

func writeSecret(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	restrictToTrusted(t, path)
}

func wantInsecure(t *testing.T, err error, path string) {
	t.Helper()
	var e *UntrustedError
	if !errors.As(err, &e) {
		t.Fatalf("got %v, want an *UntrustedError for %v", err, path)
	}
	if resolveDir(e.Path) != resolveDir(path) {
		t.Fatalf("got an error for %v (%v), want one for %v", e.Path, e.Problem, path)
	}
}

func TestTrustedPaths(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	for name, err := range map[string]error{
		"CheckDir":         CheckDir(d),
		"CheckPrivateDir":  CheckPrivateDir(d),
		"CheckAncestorDir": CheckAncestorDir(d),
		"CheckFile":        CheckFile(f),
		"CheckPrivateFile": CheckPrivateFile(f),
	} {
		if err != nil {
			t.Errorf("%v: %v", name, err)
		}
	}
}

func TestRelativePath(t *testing.T) {
	if err := CheckDir("relative"); err == nil {
		t.Fatal("relative path was accepted")
	}
}

func TestMissingPrivateFile(t *testing.T) {
	d := trustedTempDir(t)
	err := CheckPrivateFile(filepath.Join(d, "missing"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestMissingDirIsNotErrNotExist(t *testing.T) {
	d := trustedTempDir(t)
	err := CheckPrivateFile(filepath.Join(d, "missing", "key"))
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want an error that isn't fs.ErrNotExist", err)
	}
}

func TestFileIsNotDir(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	if err := CheckDir(f); err == nil {
		t.Fatal("CheckDir accepted a file")
	}
	if err := CheckAncestorDir(f); err == nil {
		t.Fatal("CheckAncestorDir accepted a file")
	}
	if err := CheckPrivateDir(f); err == nil {
		t.Fatal("CheckPrivateDir accepted a file")
	}
	if err := CheckFile(d); err == nil {
		t.Fatal("CheckFile accepted a directory")
	}
}

// resolveDir resolves symlinks in the directory part of path, such as macOS's
// /var -> /private/var, leaving the last component as it is.
func resolveDir(path string) string {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return path
	}
	return filepath.Join(dir, filepath.Base(path))
}

func TestTrustCurrentUserForTestsPanicsOutsideTests(t *testing.T) {
	gotool, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("go not found: %v", err)
	}
	out, err := exec.Command(gotool, "run", "./testdata/trustoutsidetests").CombinedOutput()
	if err == nil {
		t.Fatalf("TrustCurrentUserForTests didn't panic outside a test binary:\n%s", out)
	}
	if !strings.Contains(string(out), "called outside a test binary") {
		t.Fatalf("unexpected failure:\n%s", out)
	}
}
