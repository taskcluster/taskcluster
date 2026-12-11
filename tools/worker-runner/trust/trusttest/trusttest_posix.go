//go:build darwin || linux

package trusttest

import (
	"os"
	"testing"
)

// Restrict gives only the current user access to path.
func Restrict(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0o600)
	if fi.IsDir() {
		mode = 0o700
	}
	chmod(t, path, mode)
}

// LetOthersWrite lets every user change path.
func LetOthersWrite(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	chmod(t, path, fi.Mode().Perm()|0o022)
}

// LetOthersRead lets every user read path.
func LetOthersRead(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	chmod(t, path, fi.Mode().Perm()|0o044)
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}
