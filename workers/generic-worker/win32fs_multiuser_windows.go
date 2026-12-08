//go:build multiuser

package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/safefs"
	"golang.org/x/sys/windows"
)

const maxGrantDepth = 1024
const maxGrantErrors = 100

type granter struct {
	// The new owner
	sid *windows.SID
	// What every directory, and every other entry, of the tree is given. They
	// are the same for every node so they're only built once.
	containerSD    *windows.SECURITY_DESCRIPTOR
	leafSD         *windows.SECURITY_DESCRIPTOR
	from           *windows.SID
	fromPrivileged bool
	errs           []error
	refused        int
}

func (g *granter) refuse(err error) {
	g.refused++
	if g.refused <= maxGrantErrors {
		g.errs = append(g.errs, err)
	}
}

func (g *granter) refusals(path string) error {
	err := errors.Join(g.errs...)
	if g.refused > maxGrantErrors {
		err = errors.Join(err, fmt.Errorf("%v further entries of %q were refused", g.refused-maxGrantErrors, path))
	}
	return err
}

func privilegedOwner(sid *windows.SID) bool {
	return sid == nil ||
		sid.IsWellKnown(windows.WinLocalSystemSid) ||
		sid.IsWellKnown(windows.WinBuiltinAdministratorsSid)
}

func (g *granter) mayTake(links uint32, owner *windows.SID) bool {
	if links <= 1 {
		return true
	}
	if owner == nil {
		return false
	}
	if !g.fromPrivileged && owner.Equals(g.from) {
		return true
	}

	return !privilegedOwner(g.sid) && owner.Equals(g.sid)
}

func readOwner(handle windows.Handle, path string) (*windows.SID, error) {
	sd, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return nil, fmt.Errorf("could not read the owner of %q: %w", path, err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return nil, fmt.Errorf("could not extract the owner of %q: %w", path, err)
	}
	return owner, nil
}

// grantFullControl replaces the DACL of path with a protected descriptor
// granting inheritable full control to username, Administrators, and SYSTEM,
// plus read/execute to RESTRICTED, and takes ownership as username.
// Descendants are updated if recurse is set.
func grantFullControl(path, username string, recurse bool) error {
	if err := safefs.EnsurePrivileges(); err != nil {
		return err
	}

	sid, _, _, err := windows.LookupSID("", username)
	if err != nil {
		return fmt.Errorf("could not look up SID for user %q: %w", username, err)
	}
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return fmt.Errorf("could not look up the SID of the Administrators group: %w", err)
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return fmt.Errorf("could not look up the SID of SYSTEM: %w", err)
	}
	restricted, err := windows.CreateWellKnownSid(windows.WinRestrictedCodeSid)
	if err != nil {
		return fmt.Errorf("could not look up the SID of RESTRICTED: %w", err)
	}
	grantSD := func(inheritance uint32) (*windows.SECURITY_DESCRIPTOR, error) {
		return protectedDescriptor(path, sid, []windows.EXPLICIT_ACCESS{
			fullControlACE(sid, windows.TRUSTEE_IS_USER, inheritance),
			fullControlACE(admins, windows.TRUSTEE_IS_GROUP, inheritance),
			fullControlACE(system, windows.TRUSTEE_IS_USER, inheritance),
			// Sandboxed processes (e.g. Firefox's) run with restricted
			// tokens, which pass an access check only if both their normal
			// SIDs and one of their restricting SIDs are granted access.
			// Without this, the task's own sandboxed children can't read its
			// files directly, which made Firefox cold starts ~300 ms slower
			// (bug 2100393). Other users gain nothing: their normal SIDs
			// still match no entry here.
			readExecuteACE(restricted, inheritance),
		})
	}
	// Inheritance flags only mean anything on something that can have children
	containerSD, err := grantSD(windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT)
	if err != nil {
		return err
	}
	leafSD, err := grantSD(windows.NO_INHERITANCE)
	if err != nil {
		return err
	}

	root, err := safefs.OpenPathPinned(path, safefs.SecAccess)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(root) }()

	dir, surrogate, err := safefs.Kind(root)
	if err != nil {
		return fmt.Errorf("could not stat %q: %w", path, err)
	}

	if !dir {
		links, err := safefs.NumberOfLinks(root)
		if err != nil {
			return fmt.Errorf("could not stat %q: %w", path, err)
		}
		if links > 1 {
			return fmt.Errorf("refusing to grant access to %q: the root is a hardlink", path)
		}
	}

	owner, err := readOwner(root, path)
	if err != nil {
		return err
	}

	g := &granter{sid: sid, containerSD: containerSD, leafSD: leafSD, from: owner, fromPrivileged: privilegedOwner(owner)}

	if err := g.grantNode(path, root, dir); err != nil {
		return err
	}
	if !recurse || !dir || surrogate {
		return nil
	}

	g.grantChildren(root, path, 0)
	return g.refusals(path)
}

func fullControlACE(sid *windows.SID, trusteeType windows.TRUSTEE_TYPE, inheritance uint32) windows.EXPLICIT_ACCESS {
	return windows.EXPLICIT_ACCESS{
		AccessPermissions: safefs.FileAllAccess,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       inheritance,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  trusteeType,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}
}

func readExecuteACE(sid *windows.SID, inheritance uint32) windows.EXPLICIT_ACCESS {
	return windows.EXPLICIT_ACCESS{
		AccessPermissions: windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       inheritance,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}
}

// protectedDescriptor builds a security descriptor owned by owner whose DACL
// holds exactly access and is protected from inheriting anything. It replaces
// whatever it's applied to rather than merging into it.
func protectedDescriptor(name string, owner *windows.SID, access []windows.EXPLICIT_ACCESS) (*windows.SECURITY_DESCRIPTOR, error) {
	newDACL, err := windows.ACLFromEntries(access, nil)
	if err != nil {
		return nil, fmt.Errorf("could not build DACL for %q: %w", name, err)
	}
	newSD, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, err
	}
	if err := newSD.SetOwner(owner, false); err != nil {
		return nil, fmt.Errorf("could not set owner in security descriptor for %q: %w", name, err)
	}
	if err := newSD.SetDACL(newDACL, true, false); err != nil {
		return nil, fmt.Errorf("could not set DACL in security descriptor for %q: %w", name, err)
	}
	if err := newSD.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, fmt.Errorf("could not protect the DACL in security descriptor for %q: %w", name, err)
	}
	return newSD, nil
}

func setOwnerAndDACL(handle windows.Handle, name string, sd *windows.SECURITY_DESCRIPTOR) error {
	if err := windows.SetKernelObjectSecurity(handle, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION, sd); err != nil {
		return fmt.Errorf("could not set owner/DACL on %q: %w", name, err)
	}
	return nil
}

func (g *granter) grantNode(name string, handle windows.Handle, container bool) error {
	sd := g.leafSD
	if container {
		sd = g.containerSD
	}
	return setOwnerAndDACL(handle, name, sd)
}

func (g *granter) grantChildren(handle windows.Handle, parentPath string, depth int) {
	if depth > maxGrantDepth {
		g.refuse(fmt.Errorf("refusing to descend into %q: more than %v levels deep", parentPath, maxGrantDepth))
		return
	}

	// handle comes from a pinned open, which can already list the directory.
	// Duplicate it rather than reopening the directory, which would cost a
	// whole open per directory, so os.File can close its own copy.
	var parent windows.Handle
	if err := windows.DuplicateHandle(windows.CurrentProcess(), handle, windows.CurrentProcess(), &parent, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		g.refuse(fmt.Errorf("could not duplicate the handle of %q: %w", parentPath, err))
		return
	}
	dir := os.NewFile(uintptr(parent), parentPath)
	defer dir.Close()

	names, err := dir.Readdirnames(-1)
	if err != nil {
		g.refuse(fmt.Errorf("could not read directory %q: %w", parentPath, err))
		return
	}

	for _, name := range names {
		if err := g.grantChild(parent, name, parentPath, depth); err != nil {
			g.refuse(err)
		}
	}
}

func (g *granter) grantChild(parent windows.Handle, name, parentPath string, depth int) error {
	childPath := filepath.Join(parentPath, name)
	child, err := safefs.OpenChildPinned(parent, name, parentPath, safefs.SecAccess)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(child) }()

	dir, surrogate, err := safefs.Kind(child)
	if err != nil {
		return fmt.Errorf("could not stat %q: %w", childPath, err)
	}

	if !dir {
		links, err := safefs.NumberOfLinks(child)
		if err != nil {
			return fmt.Errorf("could not stat %q: %w", childPath, err)
		}
		// The owner only matters for hardlinks, and reading it costs a syscall
		// on every file of what can be a huge tree
		if links > 1 {
			owner, err := readOwner(child, childPath)
			if err != nil {
				return err
			}
			if !g.mayTake(links, owner) {
				if g.fromPrivileged {
					return fmt.Errorf("refusing to grant access to %q: it's a hardlink and the tree is owned by a privileged account", childPath)
				}
				return fmt.Errorf("refusing to grant access to %q: it's a hardlink that doesn't belong to the previous owner of the tree", childPath)
			}
		}
	}

	if err := g.grantNode(childPath, child, dir); err != nil {
		return err
	}
	if !dir || surrogate {
		return nil
	}

	g.grantChildren(child, childPath, depth+1)
	return nil
}

func isVolumeRoot(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	vol := filepath.VolumeName(abs)
	return vol != "" && (abs == vol || abs == vol+`\`)
}

// protectWorkerDir replaces path's DACL with a protected SYSTEM/Administrators
// descriptor so new children do not inherit Users/Everyone from a drive root.
// Descendants are left unchanged. Volume roots are skipped.
func protectWorkerDir(path string) error {
	if isVolumeRoot(path) {
		log.Printf("Not protecting %q: it is a volume root", path)
		return nil
	}
	if err := safefs.EnsurePrivileges(); err != nil {
		return err
	}
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return fmt.Errorf("could not look up the SID of the Administrators group: %w", err)
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return fmt.Errorf("could not look up the SID of SYSTEM: %w", err)
	}
	handle, err := safefs.OpenPathPinned(path, safefs.SecAccess)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	dir, surrogate, err := safefs.Kind(handle)
	if err != nil {
		return fmt.Errorf("could not stat %q: %w", path, err)
	}
	if !dir || surrogate {
		return fmt.Errorf("refusing to protect %q: it is not a directory", path)
	}

	inheritance := uint32(windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT)
	sd, err := protectedDescriptor(path, system, []windows.EXPLICIT_ACCESS{
		fullControlACE(admins, windows.TRUSTEE_IS_GROUP, inheritance),
		fullControlACE(system, windows.TRUSTEE_IS_USER, inheritance),
	})
	if err != nil {
		return err
	}
	return setOwnerAndDACL(handle, path, sd)
}
