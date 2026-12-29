//go:build windows

package perms

import (
	"bytes"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

const OWNER_ONLY_SDDL = "D:PAI(A;;FA;;;OW)"
const NOBODY = "S-1-0-0"

// Make a private file that is only readable by the current user.
func WritePrivateFile(filename string, content []byte) error {
	if filename == "" {
		// regression check for
		// https://bugzilla.mozilla.org/show_bug.cgi?id=1594353
		panic("empty filename passed to WritePrivateFile")
	}

	if err := replaceWithPrivateFile(filename, bytes.NewReader(content), false); err != nil {
		return err
	}

	return verifyPrivateToOwner(filename)
}

// Read a file, first verifying that it is a regular file (not a link or
// junction) that can only be read by the current user.
func ReadPrivateFile(filename string) ([]byte, error) {
	fi, err := os.Lstat(filename)
	if err != nil {
		return []byte{}, err
	}
	if !fi.Mode().IsRegular() {
		return []byte{}, fmt.Errorf("%s is not a regular file (mode %v)", filename, fi.Mode())
	}
	err = verifyPrivateToOwner(filename)
	if err != nil {
		return []byte{}, err
	}

	return os.ReadFile(filename)
}

// VerifyPrivateToOwner verifies that the given file can only be read by the
// file's owner, returning an error if this is not the case, or cannot be
// determined.
func verifyPrivateToOwner(filename string) (err error) {
	// We want to check the owner, group, and DACL for this file.  The DACL
	// will be verified in its SDDL form, while the owner and group are
	// checked directly.
	si, err := windows.GetNamedSecurityInfo(
		longPath(filename),
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return
	}

	if si.String() != OWNER_ONLY_SDDL {
		return fmt.Errorf("file %s did not have expected DACL; got %s, expected %s", filename, si, OWNER_ONLY_SDDL)
	}

	si, err = windows.GetNamedSecurityInfo(
		longPath(filename),
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION)
	if err != nil {
		return
	}

	owner, _, err := si.Owner()
	if err != nil {
		return
	}
	group, _, err := si.Group()
	if err != nil {
		return
	}

	currentUser, err := getCurrentUser()
	if err != nil {
		return
	}

	if owner.String() != currentUser.String() {
		return fmt.Errorf("file %s did not have expcted owner; got %s, expected %s", filename, owner, currentUser)
	}

	if group.String() != NOBODY {
		return fmt.Errorf("file %s did not have expcted group; got %s, expected %s", filename, group, NOBODY)
	}

	return
}

// Get the SID of the current user
func getCurrentUser() (*windows.SID, error) {
	token := windows.GetCurrentProcessToken()
	tokenuser, err := token.GetTokenUser()
	sid := tokenuser.User.Sid
	return sid, err
}
