package safefs

import (
	"encoding/binary"
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// posixACL encodes an access ACL granting uid 65534 read access, in the
// format of the system.posix_acl_access xattr, so that the test doesn't
// depend on setfacl being installed.
func posixACL() []byte {
	entry := func(tag, perm uint16, id uint32) []byte {
		b := make([]byte, 8)
		binary.LittleEndian.PutUint16(b, tag)
		binary.LittleEndian.PutUint16(b[2:], perm)
		binary.LittleEndian.PutUint32(b[4:], id)
		return b
	}
	const undefined = 0xffffffff
	acl := binary.LittleEndian.AppendUint32(nil, 2) // version
	acl = append(acl, entry(0x01, 6, undefined)...) // ACL_USER_OBJ rw
	acl = append(acl, entry(0x02, 4, 65534)...)     // ACL_USER nobody r
	acl = append(acl, entry(0x04, 0, undefined)...) // ACL_GROUP_OBJ
	acl = append(acl, entry(0x10, 4, undefined)...) // ACL_MASK r
	acl = append(acl, entry(0x20, 0, undefined)...) // ACL_OTHER
	return acl
}

func TestTrustedExtendedACLRefused(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	if err := unix.Setxattr(f, "system.posix_acl_access", posixACL(), 0); err != nil {
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) {
			t.Skipf("filesystem doesn't support ACLs: %v", err)
		}
		t.Fatal(err)
	}
	wantInsecure(t, CheckPrivateFile(f), f)
}
