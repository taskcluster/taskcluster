//go:build windows

package perms

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SERVICE_SDDL is OWNER_ONLY_SDDL, plus full access (FA) for Local System
// (SY) and the Administrators group (BA).
const SERVICE_SDDL = "D:PAI(A;;FA;;;OW)(A;;FA;;;SY)(A;;FA;;;BA)"

// WritePrivateFileForService is like WritePrivateFile, but also gives Local
// System and the Administrators group full access to the file, so that a
// service running as either can read it when the current user is someone
// else.
func WritePrivateFileForService(filename string, content []byte) error {
	if err := replaceWithPrivateFile(filename, content, true); err != nil {
		return err
	}
	si, err := windows.GetNamedSecurityInfo(filename, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	if si.String() != SERVICE_SDDL {
		return fmt.Errorf("file %s did not have expected DACL; got %s, expected %s", filename, si, SERVICE_SDDL)
	}
	return nil
}

// privateSecurity returns the owner, group and DACL that createPrivate and
// MkdirPrivateForService give to new files and directories, and security
// attributes that apply them at creation.
func privateSecurity(forService bool) (owner, group *windows.SID, dacl *windows.ACL, sa *windows.SecurityAttributes, err error) {
	sddl := OWNER_ONLY_SDDL
	if forService {
		sddl = SERVICE_SDDL
	}

	owner, err = getCurrentUser()
	if err != nil {
		return
	}
	group, err = windows.StringToSid(NOBODY)
	if err != nil {
		return
	}
	parsed, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return
	}
	dacl, _, err = parsed.DACL()
	if err != nil {
		return
	}

	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return
	}
	if err = sd.SetOwner(owner, false); err != nil {
		return
	}
	if err = sd.SetGroup(group, false); err != nil {
		return
	}
	if err = sd.SetDACL(dacl, true, false); err != nil {
		return
	}
	if err = sd.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return
	}
	sa = &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	return
}

// MkdirPrivateForService creates a new directory that only the current user,
// Local System and the Administrators group can access, failing if anything
// already exists at path. Its security descriptor is set at creation.
func MkdirPrivateForService(path string) error {
	owner, group, dacl, sa, err := privateSecurity(true)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(name, sa); err != nil {
		return &os.PathError{Op: "mkdir", Path: path, Err: err}
	}

	// As in createPrivate, set the security information again through a
	// handle, so that it is stored exactly as it is for files.
	handle, err := windows.CreateFile(
		name,
		windows.READ_CONTROL|windows.WRITE_DAC|windows.WRITE_OWNER,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err == nil {
		err = windows.SetSecurityInfo(
			handle,
			windows.SE_FILE_OBJECT,
			windows.OWNER_SECURITY_INFORMATION|
				windows.GROUP_SECURITY_INFORMATION|
				windows.PROTECTED_DACL_SECURITY_INFORMATION|
				windows.DACL_SECURITY_INFORMATION,
			owner,
			group,
			dacl,
			nil)
		_ = windows.CloseHandle(handle)
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("could not set the security information of %s: %w", path, err)
	}
	return nil
}

// createPrivate creates a new file owned by the current user, failing if
// anything already exists at filename. Its security descriptor is set at
// creation, so it is never accessible to anyone but its owner (and Local
// System and Administrators, if forService is set).
func createPrivate(filename string, forService bool) (*os.File, error) {
	owner, group, dacl, sa, err := privateSecurity(forService)
	if err != nil {
		return nil, err
	}

	name, err := windows.UTF16PtrFromString(filename)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_WRITE|windows.READ_CONTROL|windows.WRITE_DAC|windows.WRITE_OWNER,
		0,
		sa,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "create", Path: filename, Err: err}
	}

	// Set the same security information again, through the handle, so that it
	// is stored exactly as makePrivateToOwner stores it, and so passes
	// verifyPrivateToOwner.
	err = windows.SetSecurityInfo(
		handle,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|
			windows.GROUP_SECURITY_INFORMATION|
			windows.PROTECTED_DACL_SECURITY_INFORMATION|
			windows.DACL_SECURITY_INFORMATION,
		owner,
		group,
		dacl,
		nil)
	if err != nil {
		_ = windows.CloseHandle(handle)
		_ = os.Remove(filename)
		return nil, fmt.Errorf("could not set the security information of %s: %w", filename, err)
	}
	return os.NewFile(uintptr(handle), filename), nil
}

// isTransientRenameError reports whether a rename failed in a way that may
// clear up by itself: Windows refuses to replace a file while anything has it
// open without FILE_SHARE_DELETE (e.g. antivirus or indexing services).
func isTransientRenameError(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
