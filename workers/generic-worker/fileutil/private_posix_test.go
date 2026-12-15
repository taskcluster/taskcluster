//go:build darwin || linux || freebsd

package fileutil

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func makeReadableByEveryone(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatalf("Could not create %v: %v", path, err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatalf("Could not chmod %v: %v", path, err)
	}
}

func assertPrivate(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Could not stat %v: %v", path, err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("%v is not a regular file: %v", path, info.Mode())
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("%v has mode %#o, expected 0600", path, perm)
	}
	if uid := int(info.Sys().(*syscall.Stat_t).Uid); uid != os.Getuid() {
		t.Errorf("%v is owned by uid %v, expected %v", path, uid, os.Getuid())
	}
}

func TestCreatePrivateIgnoresPermissiveUmask(t *testing.T) {
	old := syscall.Umask(0)
	defer syscall.Umask(old)

	path := filepath.Join(t.TempDir(), "new")
	f, err := createPrivate(path)
	if err != nil {
		t.Fatalf("Could not create %v: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Could not close %v: %v", path, err)
	}
	assertPrivate(t, path)
}

func TestCreatePrivateRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	path := filepath.Join(dir, "link")
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("Could not create symlink %v: %v", path, err)
	}
	f, err := createPrivate(path)
	if err == nil {
		f.Close()
		t.Fatalf("createPrivate(%v) followed a symlink", path)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Errorf("createPrivate(%v) created the symlink target %v", path, target)
	}
}
