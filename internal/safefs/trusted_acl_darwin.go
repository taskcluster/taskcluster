package safefs

import (
	"encoding/binary"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// getattrlist(2) and fgetattrlist(2) are called through libSystem, the same
// way golang.org/x/sys/unix calls everything on darwin, since it has no
// wrapper for them and direct syscalls aren't supported on macOS.

//go:cgo_import_dynamic libc_getattrlist getattrlist "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_fgetattrlist fgetattrlist "/usr/lib/libSystem.B.dylib"

var libc_getattrlist_trampoline_addr uintptr
var libc_fgetattrlist_trampoline_addr uintptr

//go:linkname syscall_syscall6 syscall.syscall6
func syscall_syscall6(fn, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr, err syscall.Errno)

const (
	// kauthFilesecNoACL is the entry count of a kauth_filesec with no ACL.
	kauthFilesecNoACL = 0xffffffff
	// kauth_ace flags (sys/kauth.h)
	kauthACEKindMask         = 0xf
	kauthACEPermit           = 1
	kauthACEFileInherit      = 1 << 5
	kauthACEDirectoryInherit = 1 << 6
	kauthACEOnlyInherit      = 1 << 8
	kauthFilesecMagic        = 0x012cc16d
	// Sizes in a kauth_filesec: magic, owner and group GUIDs, then the
	// ACL's entry count and flags, then entries of a GUID, flags and rights.
	kauthFilesecHeader = 4 + 16 + 16 + 4 + 4
	kauthACESize       = 16 + 4 + 4
)

// checkNoExtendedACL refuses a path whose ACL has an allow entry that applies
// to it, since that can grant access the mode bits don't show (e.g. chmod +a).
// Deny entries, such as the "group:everyone deny delete" macOS puts on home
// directories, are fine. Inherit-only entries don't apply to the path itself,
// so they are fine on directories further up. On leafDir, the directory being
// checked or holding the checked file, any inheritable allow entry is refused:
// a file_inherit entry would be copied onto a file created in it, such as a
// new signing key, and a directory_inherit entry onto a new subdirectory.
// It reads the ACL with getattrlist(2): neither golang.org/x/sys nor the
// standard library wraps acl_get_link_np, and the ACL isn't visible as an
// extended attribute.
func checkNoExtendedACL(fd int, path string, leafDir bool) error {
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Commonattr:  unix.ATTR_CMN_EXTENDED_SECURITY,
	}
	buf := make([]byte, 4096)
	var errno syscall.Errno
	if fd >= 0 {
		_, _, errno = syscall_syscall6(libc_fgetattrlist_trampoline_addr, uintptr(fd), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	} else {
		p, err := unix.BytePtrFromString(path)
		if err != nil {
			return err
		}
		_, _, errno = syscall_syscall6(libc_getattrlist_trampoline_addr, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), unix.FSOPT_NOFOLLOW, 0)
	}
	if errno != 0 {
		return untrusted(path, "could not read its ACL: %v", errno)
	}
	return checkACLReply(buf, path, leafDir)
}

// checkACLReply checks a getattrlist(2) reply for ATTR_CMN_EXTENDED_SECURITY.
func checkACLReply(buf []byte, path string, leafDir bool) error {
	// The buffer holds the total length, then an attrreference_t (offset
	// relative to itself, length) pointing at a kauth_filesec. An ACL has at
	// most 128 entries, so the reply always fits the buffer; anything that
	// doesn't add up is refused rather than read past the reply.
	le := binary.LittleEndian
	if len(buf) < 12 {
		return untrusted(path, "could not read its ACL: getattrlist returned no ACL reference")
	}
	total := int(le.Uint32(buf))
	if total < 12 {
		return untrusted(path, "could not read its ACL: getattrlist returned no ACL reference")
	}
	if total > len(buf) {
		return untrusted(path, "could not read its ACL: getattrlist reply larger than the buffer")
	}
	offset, length := int32(le.Uint32(buf[4:])), int(le.Uint32(buf[8:]))
	if length == 0 {
		// No ACL, so nothing may follow the reference.
		if total != 12 {
			return untrusted(path, "could not parse its ACL")
		}
		return nil
	}
	start := 4 + int(offset)
	if length < kauthFilesecHeader || start < 12 || start+length > total {
		return untrusted(path, "could not parse its ACL")
	}
	fsec := buf[start : start+length]
	if le.Uint32(fsec) != kauthFilesecMagic {
		return untrusted(path, "could not parse its ACL")
	}
	count := le.Uint32(fsec[kauthFilesecHeader-8:])
	entries := int(count)
	if count == kauthFilesecNoACL {
		entries = 0
	}
	if length != kauthFilesecHeader+entries*kauthACESize {
		return untrusted(path, "could not parse its ACL")
	}
	for i := range entries {
		ace := fsec[kauthFilesecHeader+i*kauthACESize:]
		flags := le.Uint32(ace[16:])
		if flags&kauthACEKindMask != kauthACEPermit {
			continue
		}
		if flags&kauthACEOnlyInherit == 0 {
			return untrusted(path, "has an ACL that allows access the mode doesn't show")
		}
		if leafDir && flags&(kauthACEFileInherit|kauthACEDirectoryInherit) != 0 {
			return untrusted(path, "has an inheritable ACL entry that would give anything created in it access the mode doesn't show")
		}
	}
	return nil
}
