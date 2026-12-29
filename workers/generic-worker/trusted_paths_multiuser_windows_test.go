package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/taskcluster/taskcluster/v121/internal/safefs"
	"github.com/taskcluster/taskcluster/v121/workers/generic-worker/host"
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
	if err := host.Run("icacls", caches, "/grant", "*S-1-5-32-545:(OI)(CI)(IO)(M)"); err != nil {
		t.Fatal(err)
	}
	wantUntrusted(t, wt.check(), caches)
}

// What the worker creates in these directories inherits their ACL, so an
// existing one that others can read, or would be given read access through, is
// refused. The tasks directory only needs to be protected from changes.
func TestTrustedPathsWorkerDirsPrivate(t *testing.T) {
	const users = "*S-1-5-32-545"
	for _, tc := range []struct {
		name  string
		dir   func(wt *workerTree) string
		grant string
		ok    bool
	}{
		{"cachesDir readable", func(wt *workerTree) string { return filepath.Join(wt.workingDir, "caches") }, "(R)", false},
		{"cachesDir passes on read", func(wt *workerTree) string { return filepath.Join(wt.workingDir, "caches") }, "(OI)(CI)(IO)(RX)", false},
		{"downloadsDir passes on read", func(wt *workerTree) string { return filepath.Join(wt.workingDir, "downloads") }, "(OI)(CI)(IO)(RX)", false},
		{"reservedArtifactsDir passes on read", func(wt *workerTree) string { return wt.config.ReservedArtifactsDir }, "(OI)(CI)(IO)(RX)", false},
		{"tasksDir readable", func(wt *workerTree) string { return wt.config.TasksDir }, "(OI)(CI)(RX)", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wt := newWorkerTree(t)
			dir := tc.dir(wt)
			if err := mkdirPrivate(dir); err != nil {
				t.Fatal(err)
			}
			if err := host.Run("icacls", dir, "/grant", users+":"+tc.grant); err != nil {
				t.Fatal(err)
			}
			err := wt.check()
			if tc.ok {
				if err != nil {
					t.Fatalf("Expected %v to pass, but got: %v", dir, err)
				}
				return
			}
			wantUntrusted(t, err, dir)
		})
	}
}

// Directories the worker creates pass the check even if the directory above
// them, like a drive root, gives users write access to what is created in it.
func TestTrustedPathsCreatedUnderPermissiveParent(t *testing.T) {
	wt := newWorkerTree(t)
	drive := filepath.Join(wt.root, "drive")
	if err := mkdirPrivate(drive); err != nil {
		t.Fatal(err)
	}
	if err := host.Run("icacls", drive, "/grant", "*S-1-5-32-545:(AD)", "*S-1-5-32-545:(OI)(CI)(IO)(M)"); err != nil {
		t.Fatal(err)
	}
	wt.config.TasksDir = filepath.Join(drive, "tasks")
	wt.config.CachesDir = filepath.Join(drive, "caches")
	wt.config.DownloadsDir = filepath.Join(drive, "downloads")
	wt.config.ReservedArtifactsDir = filepath.Join(drive, "reservedArtifacts")
	if err := wt.check(); err != nil {
		t.Fatalf("Expected missing directories to be created protected, but got: %v", err)
	}
	// Task users can list the tasks directory, but not the others.
	if err := safefs.CheckPrivateDir(wt.config.TasksDir); err == nil {
		t.Errorf("Expected %v to be readable by users", wt.config.TasksDir)
	}
}

// Missing directories are created even if their paths are too long for Win32
// calls given a plain path.
func TestTrustedPathsLongDirsCreated(t *testing.T) {
	wt := newWorkerTree(t)
	long := filepath.Join(wt.root, strings.Repeat("a", 120), strings.Repeat("b", 120))
	wt.config.TasksDir = filepath.Join(long, "tasks")
	wt.config.CachesDir = filepath.Join(long, "caches")
	if err := wt.check(); err != nil {
		t.Fatalf("Expected directories with long paths to be created, but got: %v", err)
	}
}
