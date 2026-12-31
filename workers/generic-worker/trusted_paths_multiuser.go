//go:build multiuser

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/taskcluster/taskcluster/v121/internal/safefs"
	"github.com/taskcluster/taskcluster/v121/workers/generic-worker/gwconfig"
)

// trustedStateFiles are the files in the working directory in which the
// worker keeps state between runs.
var trustedStateFiles = []string{
	"current-task-user.json",
	"d2g-image-cache.json",
	"directory-caches.json",
	"file-caches.json",
	"next-task-user.json",
	"tasks-resolved-count.txt",
}

// checkConfigFile exits the worker unless the config file is protected from
// task users. It runs before the file is read. Since a file that passes can't
// be replaced by them, the file that is read is the one that was checked. A
// missing file is left for loading the config to report.
func checkConfigFile(path string) {
	if err := safefs.CheckPrivateFile(path); !errors.Is(err, fs.ErrNotExist) {
		exitOnError(UNTRUSTED_PATH, err, "Refusing to start, since config file %q isn't protected from task users", path)
	}
}

// checkTrustedPaths exits the worker unless task users are unable to change
// any of the files and directories the worker trusts. It runs once the config
// is loaded, before anything else uses them.
func checkTrustedPaths(configFile string) {
	exitOnError(INVALID_CONFIG, config.Validate(), "Invalid config")
	exitOnError(INVALID_CONFIG, validateEngineConfig(), "Invalid engine config")
	executable, err := os.Executable()
	exitOnError(INTERNAL_ERROR, err, "Could not find the path of the generic-worker executable")
	err = checkTrustedPathsIn(config, configFile, cwd, executable)
	exitOnError(UNTRUSTED_PATH, err, "Refusing to start, since a file or directory the worker relies on isn't protected from task users")
}

// checkTrustedPathsIn checks that only privileged accounts can change the
// worker's config file, executables, working directory, tasks directory,
// worker directories (cachesDir and downloadsDir only if the mounts feature is
// enabled) and state files, or any directory above them. The config
// file and state files must also be unreadable by others.
//
// On Windows, cachesDir, downloadsDir and reservedArtifactsDir must also be
// unreadable by others, since what is created in them inherits their access.
//
// A missing worker directory, or tasks directory, is created, along with any
// missing directories above it, once the nearest existing one has passed the
// check. Missing state files are fine. Nothing is repaired.
func checkTrustedPathsIn(c *gwconfig.Config, configFile, workingDir, executable string) error {
	if err := safefs.CheckPrivateFile(configFile); err != nil {
		return fmt.Errorf("config file: %w", err)
	}
	executables := []struct {
		name    string
		path    string
		enabled bool
	}{
		{"generic-worker executable", executable, true},
		{"livelogExecutable", c.LiveLogExecutable, c.EnableLiveLog},
		{"taskclusterProxyExecutable", c.TaskclusterProxyExecutable, c.EnableTaskclusterProxy},
		{"runAfterUserCreation", c.RunAfterUserCreation, c.RunAfterUserCreation != ""},
	}
	for _, e := range executables {
		if !e.enabled {
			continue
		}
		path := e.path
		if e.name != "generic-worker executable" {
			path = programPath(path)
		}
		if err := checkExecutable(path); err != nil {
			return fmt.Errorf("%v: %w", e.name, err)
		}
	}
	if err := safefs.CheckDir(workingDir); err != nil {
		return fmt.Errorf("working directory: %w", err)
	}
	abs := func(dir string) string {
		if filepath.IsAbs(dir) {
			return dir
		}
		// Not filepath.Join, which would remove any "..", which the
		// checks refuse.
		return workingDir + string(filepath.Separator) + dir
	}
	dirs := []struct {
		name   string
		path   string
		create func(string) error
		check  func(string) error
		used   bool
	}{
		// Task users need to reach their task directories.
		{"tasksDir", c.TasksDir, mkdirTraversable, safefs.CheckDir, true},
		// Only the mounts feature uses these.
		{"cachesDir", c.CachesDir, mkdirPrivate, safefs.CheckPrivateDir, c.EnableMounts},
		{"downloadsDir", c.DownloadsDir, mkdirPrivate, safefs.CheckPrivateDir, c.EnableMounts},
		{"reservedArtifactsDir", c.ReservedArtifactsDir, mkdirPrivate, safefs.CheckPrivateDir, true},
	}
	for _, d := range dirs {
		if !d.used {
			continue
		}
		if err := ensureTrustedDir(abs(d.path), d.create, d.check); err != nil {
			return fmt.Errorf("%v: %w", d.name, err)
		}
	}
	for _, name := range trustedStateFiles {
		err := safefs.CheckPrivateFile(filepath.Join(workingDir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("state file: %w", err)
		}
	}
	return nil
}

// programPath returns the file that running path starts. On Windows, a path
// without an extension runs the first match with an extension from PATHEXT,
// as exec.LookPath finds it.
func programPath(path string) string {
	if runtime.GOOS != "windows" {
		return path
	}
	if found, err := exec.LookPath(path); err == nil {
		return found
	}
	return path
}

// checkExecutable checks a program the worker runs. If path is a symlink,
// the directory holding it is checked, and then its target, which is
// resolved relative to the real directory, as the kernel resolves it.
func checkExecutable(path string) error {
	for range 40 {
		if err := safefs.CheckNoDotDot(path); err != nil {
			return err
		}
		fi, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			return safefs.CheckFile(path)
		}
		dir := filepath.Dir(path)
		if err := safefs.CheckDir(dir); err != nil {
			return err
		}
		// dir and every directory above it are trusted, so its real path
		// can't change before the program is run.
		dir, err = filepath.EvalSymlinks(dir)
		if err != nil {
			return err
		}
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		if err := safefs.CheckNoDotDot(target); err != nil {
			return fmt.Errorf("%v: target %w", path, err)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(dir, target)
		}
		path = target
	}
	return fmt.Errorf("%v: too many levels of symbolic links", path)
}

// ensureTrustedDir checks dir with check. If it is missing, it is created with
// create, as is any missing directory above it, once the nearest existing
// directory above it passes safefs.CheckAncestorDir. Someone else creating dir
// first makes create fail.
func ensureTrustedDir(dir string, create, check func(string) error) error {
	if err := safefs.CheckNoDotDot(dir); err != nil {
		return err
	}
	dir = filepath.Clean(dir)
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		parent := filepath.Dir(dir)
		if parent == dir {
			return check(dir)
		}
		if err := ensureTrustedDir(parent, create, safefs.CheckAncestorDir); err != nil {
			return err
		}
		if err := create(dir); err != nil {
			return err
		}
	}
	return check(dir)
}
