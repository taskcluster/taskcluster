package main

import (
	"path/filepath"
	"testing"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/host"
)

// On Windows, a program configured without its extension is the file that
// running it starts, found through PATHEXT.
func TestTrustedPathsProgramWithoutExtension(t *testing.T) {
	wt := newWorkerTree(t)
	exe := filepath.Join(wt.root, "bin", "livelog-noext.exe")
	if err := writePrivateFile(exe, []byte("x"), false); err != nil {
		t.Fatal(err)
	}
	wt.config.LiveLogExecutable = filepath.Join(wt.root, "bin", "livelog-noext")
	if err := wt.check(); err != nil {
		t.Fatalf("Expected %v to be found and pass, but got: %v", exe, err)
	}
	makeWritableByOthers(t, exe)
	wantUntrusted(t, wt.check(), exe)
}

// An existing worker directory whose ACL would give task users write access
// to what the worker creates in it is refused, as on Linux a default ACL is.
func TestTrustedPathsInheritableWriteOnWorkerDir(t *testing.T) {
	wt := newWorkerTree(t)
	caches := filepath.Join(wt.workingDir, "caches")
	if err := mkdirPrivate(caches); err != nil {
		t.Fatal(err)
	}
	if err := host.Run(host.SystemProgram("icacls.exe"), caches, "/grant", "*S-1-5-32-545:(OI)(CI)(IO)(M)"); err != nil {
		t.Fatal(err)
	}
	wantUntrusted(t, wt.check(), caches)
}
