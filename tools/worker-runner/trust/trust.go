// Package trust checks that the files and directories worker-runner relies
// on can't be changed by other users, using safefs. A path passes if it, and
// every directory above it, is owned by root (SYSTEM, Administrators or
// TrustedInstaller on Windows) and nobody else can change it.
//
// The checks only run when worker-runner itself runs as root (or elevated on
// Windows): otherwise its own files would fail them.
package trust

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/taskcluster/taskcluster/v118/internal/safefs"
)

// Disabled turns all checks off. It is set when worker-runner isn't
// privileged, and by tests.
var Disabled = !privileged()

// Executable returns the path of the running worker-runner binary. Only tests
// replace it, through trusttest.SetExecutable.
var Executable = os.Executable

// CheckFile checks that path is a regular file that nobody else can change,
// in a directory nobody else can create entries in.
func CheckFile(path string) error {
	return check(safefs.CheckFile, path)
}

// CheckDir checks that path is a directory that nobody else can change or
// create entries in.
func CheckDir(path string) error {
	return check(safefs.CheckDir, path)
}

// CheckPrivateFile is like CheckFile, but also checks that nobody else can
// read the file. If the file doesn't exist but its directory passes CheckDir,
// the error satisfies errors.Is(err, fs.ErrNotExist).
func CheckPrivateFile(path string) error {
	return check(safefs.CheckPrivateFile, path)
}

// CheckProgram checks the program that running path would start: path is
// looked up as exec.Command would, the directory holding it is checked, and
// if it is a symlink, so is the file it resolves to.
func CheckProgram(path string) error {
	if Disabled {
		return nil
	}
	found, err := exec.LookPath(path)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(found)
	if err != nil {
		return err
	}
	if err := safefs.CheckDir(filepath.Dir(abs)); err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	return safefs.CheckFile(resolved)
}

// CheckExecutable checks the running worker-runner binary with CheckProgram.
func CheckExecutable() error {
	if Disabled {
		return nil
	}
	exe, err := Executable()
	if err != nil {
		return fmt.Errorf("could not find the worker-runner binary: %w", err)
	}
	if err := CheckProgram(exe); err != nil {
		return fmt.Errorf("worker-runner binary %v: %w", exe, err)
	}
	return nil
}

func check(f func(string) error, path string) error {
	if Disabled {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	return f(abs)
}
