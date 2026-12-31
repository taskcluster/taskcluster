//go:build darwin || linux

package safefs

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func restrictToTrusted(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0o600)
	if fi.IsDir() {
		mode = 0o700
	}
	chmodT(t, path, mode)
}

func chmodT(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func TestFileModes(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)

	chmodT(t, f, 0o644)
	wantInsecure(t, CheckPrivateFile(f), f)
	if err := CheckFile(f); err != nil {
		t.Fatalf("CheckFile rejected a 0644 file: %v", err)
	}

	chmodT(t, f, 0o602)
	wantInsecure(t, CheckFile(f), f)
}

func TestWritableDir(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(sub, "key")
	writeSecret(t, f)

	chmodT(t, sub, 0o777)
	wantInsecure(t, CheckDir(sub), sub)
	wantInsecure(t, CheckPrivateFile(f), sub)

	chmodT(t, sub, 0o1777) // sticky doesn't help
	wantInsecure(t, CheckPrivateFile(f), sub)
}

func TestGroupWritableDir(t *testing.T) {
	d := trustedTempDir(t)
	var st syscall.Stat_t
	if err := syscall.Stat(d, &st); err != nil {
		t.Fatal(err)
	}
	chmodT(t, d, 0o770)
	if st.Gid == 0 {
		if err := CheckDir(d); err != nil {
			t.Fatalf("group write by group 0 was rejected: %v", err)
		}
		return
	}
	wantInsecure(t, CheckDir(d), d)
}

func TestSymlinks(t *testing.T) {
	d := trustedTempDir(t)
	real := filepath.Join(d, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(real, "key")
	writeSecret(t, f)

	// A symlink to the key itself is refused...
	link := filepath.Join(d, "keylink")
	if err := os.Symlink(f, link); err != nil {
		t.Fatal(err)
	}
	wantInsecure(t, CheckPrivateFile(link), link)

	// ...but a trusted symlink to a directory above it is followed, like
	// /etc -> private/etc on macOS.
	dirlink := filepath.Join(d, "dirlink")
	if err := os.Symlink("real", dirlink); err != nil {
		t.Fatal(err)
	}
	if err := CheckPrivateFile(filepath.Join(dirlink, "key")); err != nil {
		t.Fatalf("trusted directory symlink was refused: %v", err)
	}

	// The target is checked too.
	chmodT(t, real, 0o777)
	wantInsecure(t, CheckPrivateFile(filepath.Join(dirlink, "key")), real)
}

func TestNotRegular(t *testing.T) {
	d := trustedTempDir(t)
	fifo := filepath.Join(d, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	wantInsecure(t, CheckPrivateFile(fifo), fifo)
}

// A file's permissions belong to the file, not its name, so another name for
// it grants nothing, and refusing one would let a task that can create one
// (as on macOS) stop the worker starting.
func TestTrustedHardLinkAllowed(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	if err := os.Link(f, filepath.Join(d, "other")); err != nil {
		t.Fatal(err)
	}
	if err := CheckPrivateFile(f); err != nil {
		t.Fatalf("a second name was refused: %v", err)
	}
}

// The kernel resolves ".." after a symlink from the symlink's target, so
// checking the cleaned path would check a different file.
func TestDotDotRefused(t *testing.T) {
	d := trustedTempDir(t)
	for _, dir := range []string{"good", "other", "other/sub"} {
		if err := os.Mkdir(filepath.Join(d, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeSecret(t, filepath.Join(d, "good", "key"))
	writeSecret(t, filepath.Join(d, "other", "key"))
	chmodT(t, filepath.Join(d, "other", "key"), 0o666)
	if err := os.Symlink(filepath.Join(d, "other", "sub"), filepath.Join(d, "good", "link")); err != nil {
		t.Fatal(err)
	}
	if err := CheckFile(d + "/good/link/../key"); err == nil {
		t.Error("Expected a path with .. after a symlink to be refused")
	}
	// The same goes for the target of a symlink, which may start with "..".
	for target, ok := range map[string]bool{"../good": true, "link/..": false} {
		link := filepath.Join(d, "good", "dirlink")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if err := CheckDir(link); (err == nil) != ok {
			t.Errorf("Checking a symlink to %v: expected ok=%v, but got: %v", target, ok, err)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}
