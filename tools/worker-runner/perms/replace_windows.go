//go:build windows

package perms

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// OWNER_AND_SYSTEM_SDDL is OWNER_ONLY_SDDL, plus full access (FA) for Local
// System (SY).
const OWNER_AND_SYSTEM_SDDL = "D:PAI(A;;FA;;;OW)(A;;FA;;;SY)"

// WriteFilePrivateToOwnerAndSystem is like WritePrivateFile, but also gives
// Local System full access to the file, for services that run as Local
// System when the current user is someone else.
func WriteFilePrivateToOwnerAndSystem(filename string, content []byte) error {
	if err := replaceWithPrivateFile(filename, content, true); err != nil {
		return err
	}
	si, err := windows.GetNamedSecurityInfo(filename, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	if si.String() != OWNER_AND_SYSTEM_SDDL {
		return fmt.Errorf("file %s did not have expected DACL; got %s, expected %s", filename, si, OWNER_AND_SYSTEM_SDDL)
	}
	return nil
}

// createPrivate creates a new file owned by the current user, failing if
// anything already exists at filename. Its security descriptor is set at
// creation, so it is never accessible to anyone but its owner (and Local
// System, if allowSystem is set).
func createPrivate(filename string, allowSystem bool) (*os.File, error) {
	sddl := OWNER_ONLY_SDDL
	if allowSystem {
		sddl = OWNER_AND_SYSTEM_SDDL
	}

	owner, err := getCurrentUser()
	if err != nil {
		return nil, err
	}
	group, err := windows.StringToSid(NOBODY)
	if err != nil {
		return nil, err
	}
	parsed, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, err
	}
	dacl, _, err := parsed.DACL()
	if err != nil {
		return nil, err
	}

	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, err
	}
	if err := sd.SetOwner(owner, false); err != nil {
		return nil, err
	}
	if err := sd.SetGroup(group, false); err != nil {
		return nil, err
	}
	if err := sd.SetDACL(dacl, true, false); err != nil {
		return nil, err
	}
	if err := sd.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))

	name, err := windows.UTF16PtrFromString(filename)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_WRITE|windows.READ_CONTROL|windows.WRITE_DAC|windows.WRITE_OWNER,
		0,
		&sa,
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
