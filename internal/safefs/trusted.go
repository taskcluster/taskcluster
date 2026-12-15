package safefs

// This file checks that files and directories a privileged process trusts
// can't be changed by unprivileged users.
//
// A path is trusted if every directory on it, from the filesystem root down,
// is owned by a privileged account and can't be modified by anyone else, and
// the file or directory it names meets the same rule. Privileged accounts are
// root on posix, and SYSTEM, Administrators and TrustedInstaller on Windows:
// the accounts a multiuser generic-worker or worker-runner runs as. A path
// that passes is therefore usable by them, whoever runs the check.
//
// Nothing is ever repaired: a path that doesn't meet the rules is reported as
// an error, because the cause isn't known.

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"
)

// trustCurrentUser also trusts the account the current process runs as. Only
// tests set it, so that they can run as an ordinary user.
var trustCurrentUser = false

// TrustCurrentUserForTests makes the checks also trust the account the current
// process runs as, so that tests of packages using safefs can run as an
// ordinary user. Only call it from TestMain, before any check runs; it can't
// be undone. It panics outside a test binary.
func TrustCurrentUserForTests() {
	if !testing.Testing() {
		panic("safefs.TrustCurrentUserForTests called outside a test binary")
	}
	trustCurrentUser = true
}

// UntrustedError reports a path that isn't trusted.
type UntrustedError struct {
	// Path is the file or directory that failed the check, which may be an
	// ancestor of the path that was checked.
	Path string
	// Problem says what is wrong with Path.
	Problem string
}

func (e *UntrustedError) Error() string {
	return fmt.Sprintf("%v: %v", e.Path, e.Problem)
}

func untrusted(path, format string, args ...any) error {
	return &UntrustedError{Path: path, Problem: fmt.Sprintf(format, args...)}
}

type trustKind int

const (
	// trustedDir is a directory nobody else can change, or create entries in.
	trustedDir trustKind = iota
	// trustedFile is a regular file nobody else can change (others may read it).
	trustedFile
	// privateFile is a regular file nobody else can access at all.
	privateFile
)

// CheckDir checks that path is a directory that only privileged accounts can
// change or create entries in, and that the same is true of every directory
// above it, except that those may let others create entries.
func CheckDir(path string) error {
	return checkTrusted(path, trustedDir)
}

// CheckFile checks that path is a regular file, not a symlink, that only
// privileged accounts can change, in a directory that passes CheckDir.
func CheckFile(path string) error {
	return checkTrusted(path, trustedFile)
}

// CheckPrivateFile is like CheckFile, but also checks that nobody except
// privileged accounts can read the file.
//
// If the file doesn't exist but its directory passes CheckDir, it returns an
// error satisfying errors.Is(err, fs.ErrNotExist): nobody else can create the
// file there later.
func CheckPrivateFile(path string) error {
	return checkTrusted(path, privateFile)
}

func checkTrusted(path string, k trustKind) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%v: not an absolute path", path)
	}
	return checkTrustedAbs(filepath.Clean(path), k)
}

// missingError reports a missing private file in a trusted directory.
type missingError struct {
	path string
}

func (e *missingError) Error() string { return e.path + ": does not exist" }
func (e *missingError) Unwrap() error { return fs.ErrNotExist }
