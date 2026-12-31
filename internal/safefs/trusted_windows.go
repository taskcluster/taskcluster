//go:build windows

package safefs

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// File access rights (winnt.h). Directory rights share the same bits.
const (
	fileReadData        = 0x0001 // FILE_LIST_DIRECTORY on directories
	fileWriteData       = 0x0002 // FILE_ADD_FILE
	fileAppendData      = 0x0004 // FILE_ADD_SUBDIRECTORY
	fileReadEA          = 0x0008
	fileWriteEA         = 0x0010
	fileExecute         = 0x0020 // FILE_TRAVERSE
	fileDeleteChild     = 0x0040
	fileWriteAttributes = 0x0100
	accessDelete        = 0x00010000
	writeDAC            = 0x00040000
	writeOwner          = 0x00080000

	fileGenericRead    = 0x00120089
	fileGenericWrite   = 0x00120116
	fileGenericExecute = 0x001200a0
	fileAllAccess      = 0x001f01ff

	genericAll     = 0x10000000
	genericExecute = 0x20000000
	genericWrite   = 0x40000000
	genericRead    = 0x80000000

	accessAllowedACEType = 0
	accessDeniedACEType  = 1
	objectInheritACE     = 0x01
	containerInheritACE  = 0x02
	inheritOnlyACE       = 0x08
)

// Rights an untrusted account must not hold on any entry of a trusted path:
// they would let it delete, rename or take over the entry, or change its
// permissions.
const takeoverRights = accessDelete | writeDAC | writeOwner | fileWriteAttributes | fileWriteEA

const (
	// ancestorDirRights is what an untrusted account must not hold on a
	// directory above the one being checked. Creating entries is allowed,
	// since C:\ lets Authenticated Users create folders, and so is writing
	// attributes, which C:\ProgramData lets Users do: an ancestor is never
	// empty, so it can't be turned into a junction.
	ancestorDirRights = accessDelete | writeDAC | writeOwner | fileDeleteChild
	// leafDirRights also stops untrusted accounts creating entries in the
	// checked directory, or the directory holding the checked file.
	leafDirRights = takeoverRights | fileDeleteChild | fileWriteData | fileAppendData
	fileRights    = takeoverRights | fileWriteData | fileAppendData
	// inheritedDirRights is what an untrusted account must not be given, by
	// an inheritable ACE on a directory checked with CheckDir, on the entries
	// later created in it.
	inheritedDirRights = leafDirRights | fileRights
	privateRights      = fileRights | fileReadData | fileReadEA | fileExecute
	// privateDirRights is what an untrusted account must not hold on a
	// directory checked with CheckPrivateDir, nor be given on the entries
	// later created in it.
	privateDirRights = leafDirRights | privateRights
)

var rightNames = []struct {
	bit  uint32
	name string
}{
	{fileReadData, "read data"},
	{fileWriteData, "write data / add file"},
	{fileAppendData, "append data / add subdirectory"},
	{fileReadEA, "read extended attributes"},
	{fileWriteEA, "write extended attributes"},
	{fileExecute, "execute / traverse"},
	{fileDeleteChild, "delete child"},
	{fileWriteAttributes, "write attributes"},
	{accessDelete, "delete"},
	{writeDAC, "change permissions"},
	{writeOwner, "take ownership"},
}

func describeRights(mask uint32) string {
	var names []string
	for _, r := range rightNames {
		if mask&r.bit != 0 {
			names = append(names, r.name)
		}
	}
	return strings.Join(names, ", ")
}

func mapGeneric(mask uint32) uint32 {
	if mask&genericRead != 0 {
		mask |= fileGenericRead
	}
	if mask&genericWrite != 0 {
		mask |= fileGenericWrite
	}
	if mask&genericExecute != 0 {
		mask |= fileGenericExecute
	}
	if mask&genericAll != 0 {
		mask |= fileAllAccess
	}
	return mask
}

var (
	trustedOnce sync.Once
	trustedSIDs []*windows.SID
	trustedErr  error
)

// trusted returns SYSTEM, Administrators, TrustedInstaller, and two
// placeholders that never grant anything to an untrusted account by
// themselves: CREATOR OWNER and OWNER RIGHTS (whose owner is checked
// separately).
func trusted() ([]*windows.SID, error) {
	trustedOnce.Do(func() {
		for _, s := range []string{
			"S-1-5-18",     // SYSTEM
			"S-1-5-32-544", // Administrators
			"S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464", // TrustedInstaller
			"S-1-3-0", // CREATOR OWNER
			"S-1-3-4", // OWNER RIGHTS
		} {
			sid, err := windows.StringToSid(s)
			if err != nil {
				trustedErr = err
				return
			}
			trustedSIDs = append(trustedSIDs, sid)
		}
		if trustCurrentUser {
			user, err := windows.GetCurrentProcessToken().GetTokenUser()
			if err != nil {
				trustedErr = fmt.Errorf("could not get the user of the current process: %w", err)
				return
			}
			trustedSIDs = append(trustedSIDs, user.User.Sid)
		}
	})
	return trustedSIDs, trustedErr
}

func isTrusted(sid *windows.SID, trustedSIDs []*windows.SID) bool {
	return slices.ContainsFunc(trustedSIDs, sid.Equals)
}

func accountName(sid *windows.SID) string {
	account, domain, _, err := sid.LookupAccount("")
	if err != nil {
		return sid.String()
	}
	if domain == "" {
		return account
	}
	return domain + `\` + account
}

func checkTrustedAbs(path string, k trustKind) error {
	root, components, err := splitAbsPath(path)
	if err != nil {
		return err
	}
	// Index of the directory that must not let others create entries: the
	// checked directory, or the one holding the checked file.
	leafDir := len(components)
	if !k.isDir() {
		leafDir--
		if leafDir < 0 {
			return fmt.Errorf("%v: not a file", path)
		}
	}
	rights := func(i int) uint32 {
		switch {
		case i < leafDir || k == ancestorDir:
			return ancestorDirRights
		case i == leafDir && k == privateDir:
			return privateDirRights
		case i == leafDir:
			return leafDirRights
		case k == trustedFile:
			return fileRights
		default:
			return privateRights
		}
	}

	const access = windows.READ_CONTROL | windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
	handle, err := openVolumeRoot(root, access|windows.FILE_LIST_DIRECTORY)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	// inherited returns the rights that inheritable ACEs on entry i must not
	// pass on to untrusted accounts: only a directory checked with CheckDir or
	// CheckPrivateDir is trusted for what is later created in it.
	inherited := func(i int) uint32 {
		switch {
		case i < len(components):
			return 0
		case k == privateDir:
			return privateDirRights
		case k == trustedDir:
			return inheritedDirRights
		default:
			return 0
		}
	}
	if err := checkTrustedEntry(handle, root, false, rights(0), inherited(0)); err != nil {
		return err
	}

	// Each component is opened relative to its parent's handle, without
	// following reparse points, as in OpenPath. FILE_OPEN_FOR_BACKUP_INTENT
	// is ignored unless the privileges backing it were enabled, so this also
	// works for an unprivileged user, e.g. one creating keys.
	current := root
	for i, name := range components {
		isFile := !k.isDir() && i == len(components)-1
		childAccess := uint32(access)
		if !isFile {
			childAccess |= windows.FILE_LIST_DIRECTORY
		}
		child, err := childAt(handle, name, current, childAccess, shareAll, windows.FILE_OPEN, 0)
		next := filepath.Join(current, name)
		if err != nil {
			if isFile && k == privateFile && absent(err) {
				return &missingError{path: next}
			}
			// %v rather than %w: only a missing private file, in a
			// checked directory, counts as fs.ErrNotExist.
			return fmt.Errorf("%v: %v", next, err)
		}
		_ = windows.CloseHandle(handle)
		handle, current = child, next
		if err := checkTrustedEntry(handle, current, isFile, rights(i+1), inherited(i+1)); err != nil {
			return err
		}
	}
	return nil
}

func checkTrustedEntry(handle windows.Handle, path string, isFile bool, forbidden, inherited uint32) error {
	isDir, surrogate, err := Kind(handle)
	if err != nil {
		return fmt.Errorf("%v: %v", path, err)
	}
	switch {
	case surrogate:
		return untrusted(path, "is a junction or link")
	case isFile && isDir:
		return untrusted(path, "is a directory, not a file")
	case !isFile && !isDir:
		// A configuration problem rather than a trust one, as on posix.
		return fmt.Errorf("%v: not a directory", path)
	}
	sd, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("%v: could not read its security descriptor: %v", path, err)
	}
	trustedSIDs, err := trusted()
	if err != nil {
		return err
	}
	return checkDescriptor(path, sd, forbidden, inherited, trustedSIDs)
}

// checkDescriptor checks that a trusted account owns the entry, that no
// allow ACE that applies to it grants an untrusted account any forbidden
// right, and that no inheritable allow ACE passes any inherited right on to
// an untrusted account for entries created in it. Deny ACEs are ignored, so
// the check never relies on them.
func checkDescriptor(path string, sd *windows.SECURITY_DESCRIPTOR, forbidden, inherited uint32, trustedSIDs []*windows.SID) error {
	owner, _, err := sd.Owner()
	if err != nil {
		return fmt.Errorf("%v: could not read its owner: %v", path, err)
	}
	if owner == nil {
		return untrusted(path, "has no owner")
	}
	if !isTrusted(owner, trustedSIDs) {
		return untrusted(path, "is owned by %v", accountName(owner))
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("%v: could not read its DACL: %v", path, err)
	}
	if dacl == nil {
		return untrusted(path, "has no DACL, so everyone has full access")
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return fmt.Errorf("%v: could not read ACE %v: %v", path, i, err)
		}
		appliesHere := ace.Header.AceFlags&inheritOnlyACE == 0
		passedOn := inherited != 0 && ace.Header.AceFlags&(objectInheritACE|containerInheritACE) != 0
		if !appliesHere && !passedOn {
			continue
		}
		switch ace.Header.AceType {
		case accessDeniedACEType:
			continue
		case accessAllowedACEType:
		default:
			return untrusted(path, "has an ACE of unsupported type %v", ace.Header.AceType)
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if isTrusted(sid, trustedSIDs) {
			continue
		}
		mask := mapGeneric(uint32(ace.Mask))
		if bad := mask & forbidden; appliesHere && bad != 0 {
			return untrusted(path, "grants %v: %v", accountName(sid), describeRights(bad))
		}
		if bad := mask & inherited; passedOn && bad != 0 {
			return untrusted(path, "passes on to %v, for entries created in it: %v", accountName(sid), describeRights(bad))
		}
	}
	return nil
}
