// Package trust checks that the files and directories worker-runner relies
// on can't be changed by other users, using safefs. A path passes if it, and
// every directory above it, is owned by root (SYSTEM, Administrators or
// TrustedInstaller on Windows) and nobody else can change it.
//
// The checks only run when worker-runner itself runs as root (or SYSTEM on
// Windows): otherwise its own files would fail them.
package trust

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/taskcluster/taskcluster/v120/internal/safefs"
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

// maxLinks limits how many symlinks CheckProgram follows.
const maxLinks = 40

// CheckProgram checks the program that running path would start. path is
// looked up as exec.Command would. If it is a symlink, the chain is followed
// one link at a time, checking the directory holding each link, since a link
// in a directory others can change could be pointed elsewhere; the file at
// the end of the chain must pass CheckFile.
func CheckProgram(path string) error {
	if Disabled {
		return nil
	}
	found, err := exec.LookPath(path)
	if err != nil {
		return err
	}
	current, err := filepath.Abs(found)
	if err != nil {
		return err
	}
	for range maxLinks {
		if err := safefs.CheckDir(filepath.Dir(current)); err != nil {
			return err
		}
		fi, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			return safefs.CheckFile(current)
		}
		target, err := os.Readlink(current)
		if err != nil {
			return err
		}
		if !filepath.IsAbs(target) {
			// resolve a relative target from the directory the link is
			// really in, as the kernel does (".." in the target can't be
			// resolved textually if the path to the link went through a
			// symlink); that path has passed CheckDir, so only trusted
			// links are followed
			dir, err := filepath.EvalSymlinks(filepath.Dir(current))
			if err != nil {
				return err
			}
			target = filepath.Join(dir, target)
		}
		current = filepath.Clean(target)
	}
	return fmt.Errorf("%v: too many levels of symbolic links", path)
}

// CheckPathList checks that nobody else can add programs to the directories
// in list, a PATH-style list, or create any of them that don't exist. Every
// entry must be an absolute path.
func CheckPathList(list string) error {
	if Disabled {
		return nil
	}
	return safefs.CheckPathList(list)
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
