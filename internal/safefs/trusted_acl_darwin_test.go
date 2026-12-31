package safefs

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func chmodACL(t *testing.T, path, entry string) {
	t.Helper()
	if out, err := exec.Command("/bin/chmod", "+a", entry, path).CombinedOutput(); err != nil {
		t.Fatalf("chmod +a %q %v: %v\n%s", entry, path, err, out)
	}
}

func TestTrustedExtendedACLRefused(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	if err := CheckPrivateFile(f); err != nil {
		t.Fatalf("file without an ACL was refused: %v", err)
	}
	chmodACL(t, f, "everyone deny delete")
	if err := CheckPrivateFile(f); err != nil {
		t.Fatalf("a deny-only ACL was refused: %v", err)
	}
	chmodACL(t, f, "nobody allow read")
	wantInsecure(t, CheckPrivateFile(f), f)
}

// An inheritable entry on the directory a key is written into would be copied
// onto the new key, so it is refused there, but allowed further up.
func TestTrustedInheritableACLRefusedOnLeafDir(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	chmodACL(t, sub, "everyone allow read,file_inherit,only_inherit")
	wantInsecure(t, CheckDir(sub), sub)
	wantInsecure(t, CheckPrivateFile(filepath.Join(sub, "key")), sub)

	// Further up it doesn't reach files in a directory that already exists.
	child := filepath.Join(sub, "child")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	// Drop the entry child inherited when it was created.
	if out, err := exec.Command("/bin/chmod", "-N", child).CombinedOutput(); err != nil {
		t.Fatalf("chmod -N %v: %v\n%s", child, err, out)
	}
	if err := CheckDir(child); err != nil {
		t.Fatalf("an inheritable entry on an ancestor was refused: %v", err)
	}
}

func TestTrustedDenyACLAllowed(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	chmodACL(t, sub, "everyone deny delete")
	if err := CheckDir(sub); err != nil {
		t.Fatalf("a deny-only ACL on a directory was refused: %v", err)
	}
}

func TestTrustedAncestorACLRefused(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(sub, "key")
	writeSecret(t, f)
	chmodACL(t, d, "everyone allow list")
	wantInsecure(t, CheckPrivateFile(f), d)
}

func TestTrustedDirExtendedACLRefused(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	chmodACL(t, sub, "everyone allow add_file")
	wantInsecure(t, CheckDir(sub), sub)
}

// A directory_inherit entry would be copied onto a new subdirectory, so it is
// refused on the leaf directory too.
func TestTrustedDirectoryInheritACLRefusedOnLeafDir(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	chmodACL(t, sub, "everyone allow list,directory_inherit,only_inherit")
	wantInsecure(t, CheckDir(sub), sub)
	wantInsecure(t, CheckPrivateFile(filepath.Join(sub, "key")), sub)
}

// An inherit-only entry above the key's directory doesn't reach the key.
func TestTrustedInheritOnlyACLAllowedAboveFile(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(sub, "key")
	writeSecret(t, f)
	// Set after sub and the key exist, so neither inherits it.
	chmodACL(t, d, "everyone allow read,list,file_inherit,directory_inherit,only_inherit")
	if err := CheckPrivateFile(f); err != nil {
		t.Fatalf("an inherit-only entry above the key's directory was refused: %v", err)
	}
}

// aclReply builds a getattrlist reply holding a kauth_filesec with the given
// entry count field and ACE flags.
func aclReply(count uint32, flags ...uint32) []byte {
	le := binary.LittleEndian
	fsec := make([]byte, kauthFilesecHeader+len(flags)*kauthACESize)
	le.PutUint32(fsec, kauthFilesecMagic)
	le.PutUint32(fsec[kauthFilesecHeader-8:], count)
	for i, f := range flags {
		le.PutUint32(fsec[kauthFilesecHeader+i*kauthACESize+16:], f)
	}
	buf := make([]byte, 4096)
	le.PutUint32(buf, uint32(12+len(fsec)))
	le.PutUint32(buf[4:], 8)
	le.PutUint32(buf[8:], uint32(len(fsec)))
	copy(buf[12:], fsec)
	return buf
}

func TestACLReplyParsing(t *testing.T) {
	le := binary.LittleEndian
	const deny, allow = 2, kauthACEPermit // KAUTH_ACE_DENY, KAUTH_ACE_PERMIT
	ok := map[string][]byte{
		"no ACL":       aclReply(kauthFilesecNoACL),
		"empty ACL":    aclReply(0),
		"deny entry":   aclReply(1, deny),
		"inherit-only": aclReply(1, allow|kauthACEFileInherit|kauthACEOnlyInherit),
	}
	noRef := make([]byte, 4096)
	le.PutUint32(noRef, 12)
	ok["no filesec"] = noRef
	for name, buf := range ok {
		if err := checkACLReply(buf, "/p", false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	bad := map[string][]byte{
		"allow entry": aclReply(1, allow),
		// The entry count says 0, but the filesec holds an entry.
		"count short of payload": aclReply(0, allow),
		"no-ACL with payload":    aclReply(kauthFilesecNoACL, allow),
		"count past payload":     aclReply(2, deny),
	}
	// The filesec runs past the end of the reply.
	past := aclReply(1, deny)
	le.PutUint32(past, 12+kauthFilesecHeader)
	bad["filesec past reply"] = past
	// The reply claims more than the buffer holds.
	huge := aclReply(1, deny)
	le.PutUint32(huge, 4097)
	bad["reply past buffer"] = huge
	short := make([]byte, 4096)
	le.PutUint32(short, 4)
	bad["no reference"] = short
	// The filesec would start inside the reply header.
	overlap := aclReply(1, deny)
	le.PutUint32(overlap[4:], 0)
	bad["filesec overlaps header"] = overlap
	bad["short buffer"] = make([]byte, 8)
	// The reference has no length, but the reply goes on past the header.
	emptyRef := aclReply(1, allow)
	le.PutUint32(emptyRef[8:], 0)
	bad["empty reference with payload"] = emptyRef
	magic := aclReply(1, deny)
	le.PutUint32(magic[12:], 0)
	bad["bad magic"] = magic
	for name, buf := range bad {
		t.Run(name, func(t *testing.T) { wantInsecure(t, checkACLReply(buf, "/p", false), "/p") })
	}
	if err := checkACLReply(aclReply(1, allow|kauthACEDirectoryInherit|kauthACEOnlyInherit), "/p", true); err == nil {
		t.Error("directory_inherit entry accepted on the leaf directory")
	}
}

// CheckPrivateDir and CheckAncestorDir judge the checked directory itself, not
// the one above it, by what it passes on, as CheckDir does.
func TestTrustedInheritableACLOtherDirChecks(t *testing.T) {
	for name, check := range map[string]func(string) error{
		"CheckDir":         CheckDir,
		"CheckPrivateDir":  CheckPrivateDir,
		"CheckAncestorDir": CheckAncestorDir,
	} {
		t.Run(name, func(t *testing.T) {
			d := trustedTempDir(t)
			sub := filepath.Join(d, "caches")
			if err := os.Mkdir(sub, 0o700); err != nil {
				t.Fatal(err)
			}
			// Set after sub exists, so sub doesn't inherit it.
			chmodACL(t, d, "everyone allow read,file_inherit,only_inherit")
			if err := check(sub); err != nil {
				t.Fatalf("an inheritable entry on the directory above was refused: %v", err)
			}
			chmodACL(t, sub, "everyone allow read,file_inherit,only_inherit")
			wantInsecure(t, check(sub), sub)
		})
	}
}
