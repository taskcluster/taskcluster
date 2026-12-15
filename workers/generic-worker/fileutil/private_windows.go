package fileutil

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/safefs"
	"golang.org/x/sys/windows"
)

// createPrivate creates a new file at path, failing if anything already exists
// there. The file is created with the security descriptor SecureFiles sets:
// owned by the Administrators group, with a protected DACL giving full control
// to that group and nothing to anyone else.
func createPrivate(path string) (*os.File, error) {
	sd, err := privateSecurityDescriptor()
	if err != nil {
		return nil, err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_WRITE,
		0,
		&sa,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "create", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

func privateSecurityDescriptor() (*windows.SECURITY_DESCRIPTOR, error) {
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, fmt.Errorf("could not look up the SID of the Administrators group: %w", err)
	}

	dacl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: safefs.FileAllAccess,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(administrators),
		},
	}}, nil)
	if err != nil {
		return nil, fmt.Errorf("could not build a DACL granting the Administrators group full control: %w", err)
	}

	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, fmt.Errorf("could not create a security descriptor: %w", err)
	}
	if err := sd.SetOwner(administrators, false); err != nil {
		return nil, fmt.Errorf("could not set the owner in the security descriptor: %w", err)
	}
	if err := sd.SetDACL(dacl, true, false); err != nil {
		return nil, fmt.Errorf("could not set the DACL in the security descriptor: %w", err)
	}
	if err := sd.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, fmt.Errorf("could not protect the DACL in the security descriptor: %w", err)
	}
	return sd, nil
}
