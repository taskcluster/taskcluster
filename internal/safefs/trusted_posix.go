//go:build darwin || linux

package safefs

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func trustedUID(uid uint32) bool {
	return uid == 0 || (trustCurrentUser && uid == uint32(os.Geteuid()))
}

func checkTrustedAbs(path string, k trustKind) error {
	return checkTrustedWalk(path, k, 0)
}

// checkTrustedWalk opens each directory on path relative to the previous one,
// without following symlinks, and checks it. A symlink is followed only if a
// trusted account owns it and it is in a directory that has already been
// checked, so nobody else could have created or replaced it.
func checkTrustedWalk(path string, k trustKind, links int) error {
	if links > maxTrustedLinks {
		return fmt.Errorf("%v: too many levels of symbolic links", path)
	}
	components, err := splitAbsPath(path)
	if err != nil {
		return err
	}
	fd, err := unix.Open("/", dirFlags, 0)
	if err != nil {
		return fmt.Errorf("/: %v", err)
	}
	defer func() { unix.Close(fd) }()

	// The directory that must not pass anything on to files created in it:
	// the checked directory, or the one holding the checked file.
	leafDir := len(components)
	if !k.isDir() {
		leafDir--
	}
	current := "/"
	if err := checkTrustedDir(fd, current, leafDir == 0); err != nil {
		return err
	}
	for i, name := range components {
		last := i == len(components)-1
		next := filepath.Join(current, name)

		var st unix.Stat_t
		if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			if err == unix.ENOENT && last && k == privateFile {
				return &missingError{path: next}
			}
			// %v rather than %w: only a missing private file, in a
			// checked directory, counts as fs.ErrNotExist.
			return fmt.Errorf("%v: %v", next, err)
		}

		if st.Mode&unix.S_IFMT == unix.S_IFLNK {
			if last && !k.isDir() {
				return untrusted(next, "is a symlink")
			}
			if !trustedUID(st.Uid) {
				return untrusted(next, "is a symlink owned by uid %v", st.Uid)
			}
			target, err := readLinkAt(fd, name)
			if err != nil {
				return fmt.Errorf("%v: %v", next, err)
			}
			if err := CheckNoDotDot(target); err != nil {
				return fmt.Errorf("%v: target %w", next, err)
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(current, target)
			}
			return checkTrustedWalk(filepath.Join(append([]string{target}, components[i+1:]...)...), k, links+1)
		}

		if last && !k.isDir() {
			// The directory holding the file has been checked, so the
			// file can't be replaced between this check and its use.
			return checkTrustedFile(next, &st, k)
		}

		child, err := unix.Openat(fd, name, dirFlags, 0)
		if err != nil {
			return fmt.Errorf("%v: %v", next, err)
		}
		unix.Close(fd)
		fd, current = child, next
		if err := checkTrustedDir(fd, current, i+1 == leafDir); err != nil {
			return err
		}
	}
	return nil
}

func checkTrustedDir(fd int, path string, leafDir bool) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return fmt.Errorf("%v: %v", path, err)
	}
	if err := checkOwnerAndWrite(path, &st); err != nil {
		return err
	}
	return checkNoExtendedACL(fd, path, leafDir)
}

func checkTrustedFile(path string, st *unix.Stat_t, k trustKind) error {
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return untrusted(path, "is not a regular file")
	}
	if err := checkOwnerAndWrite(path, st); err != nil {
		return err
	}
	if k == privateFile && st.Mode&0o077 != 0 {
		return untrusted(path, "is accessible by group or others (mode %#o)", st.Mode&0o777)
	}
	// The file's directory has been checked, so reading its ACL by path
	// can't be redirected.
	return checkNoExtendedACL(-1, path, false)
}

// checkOwnerAndWrite checks that a trusted account owns path and nobody else
// can write to it. Group write is allowed only for group 0 (root or wheel),
// whose members are privileged anyway.
func checkOwnerAndWrite(path string, st *unix.Stat_t) error {
	if !trustedUID(st.Uid) {
		return untrusted(path, "is owned by uid %v", st.Uid)
	}
	if st.Mode&unix.S_IWOTH != 0 {
		return untrusted(path, "is writable by others (mode %#o)", st.Mode&0o7777)
	}
	if st.Mode&unix.S_IWGRP != 0 && st.Gid != 0 {
		return untrusted(path, "is writable by group %v (mode %#o)", st.Gid, st.Mode&0o7777)
	}
	return nil
}
