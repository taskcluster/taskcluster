package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// privateSecurityAttributes returns security attributes for a new file or
// directory that only SYSTEM and Administrators can access, and that doesn't
// inherit anything from its parent: exactly what the worker, running as
// SYSTEM, accepts. Applying them at creation means the file is never
// accessible to anyone else, even briefly.
func privateSecurityAttributes(dir bool) (*windows.SecurityAttributes, error) {
	// Directories pass the same access on to what is created in them.
	inherit := ""
	if dir {
		inherit = "OICI"
	}
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf("D:P(A;%[1]v;FA;;;SY)(A;%[1]v;FA;;;BA)", inherit))
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(sizeOfSecurityAttributes)
	return sa, nil
}

var sizeOfSecurityAttributes = unsafe.Sizeof(windows.SecurityAttributes{})

// longPath returns path in the extended-length form (\\?\...) if it is too long
// for Win32 calls given a plain path, as the os package does for its own calls.
// That form isn't normalised by Windows, so the path is made absolute and
// cleaned first.
func longPath(path string) string {
	if strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) {
		return path
	}
	abs, err := filepath.Abs(path)
	// 248 is the limit for directories (MAX_PATH less room for an 8.3 name).
	if err != nil || len(abs) < 248 {
		return path
	}
	if strings.HasPrefix(abs, `\\`) {
		return `\\?\UNC\` + abs[2:]
	}
	return `\\?\` + abs
}

// writePrivateFile writes data to a new file at path that only SYSTEM and
// Administrators can access. If replace is true, an
// existing file is deleted first rather than reused, so no handle opened on
// it beforehand can see the new content.
func writePrivateFile(path string, data []byte, replace bool) error {
	if replace {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	sa, err := privateSecurityAttributes(false)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return err
	}
	// CREATE_NEW fails if anything, including a symlink, is at path.
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE, 0, sa, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return &os.PathError{Op: "create", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// mkdirPrivate creates dir, and any missing parents, so that only SYSTEM and
// Administrators can access them. Existing directories
// are left unchanged.
func mkdirPrivate(dir string) error {
	if fi, err := os.Stat(dir); err == nil {
		if !fi.IsDir() {
			return fmt.Errorf("%v is not a directory", dir)
		}
		return nil
	}
	if parent := filepath.Dir(dir); parent != dir {
		if err := mkdirPrivate(parent); err != nil {
			return err
		}
	}
	sa, err := privateSecurityAttributes(true)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(longPath(dir))
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(p, sa); err != nil {
		return &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return nil
}
