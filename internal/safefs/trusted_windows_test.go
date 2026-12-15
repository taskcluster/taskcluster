//go:build windows

package safefs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// restrict gives path a protected DACL granting full control to SYSTEM,
// Administrators and the current user only.
func restrictToTrusted(t *testing.T, path string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	icacls(t, path, "/inheritance:r", "/grant:r",
		"*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F", "*"+user.User.Sid.String()+":(OI)(CI)F")
}

func icacls(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("icacls", args...).CombinedOutput(); err != nil {
		t.Fatalf("icacls %v: %v\n%s", args, err, out)
	}
}

// Users, Authenticated Users and Everyone, as granted by icacls.
const users = "*S-1-5-32-545"

func TestUsersCanRead(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	icacls(t, f, "/grant", users+":(RX)")
	wantInsecure(t, CheckPrivateFile(f), f)
	if err := CheckFile(f); err != nil {
		t.Fatalf("CheckFile rejected a file Users can read: %v", err)
	}
}

func TestUsersCanModifyFile(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	icacls(t, f, "/grant", users+":(M)")
	wantInsecure(t, CheckFile(f), f)
}

func TestUsersCanCreateInDir(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	restrictToTrusted(t, sub)
	f := filepath.Join(sub, "key")
	writeSecret(t, f)

	// Creating entries is allowed in a directory above the checked one...
	icacls(t, d, "/grant", users+":(AD)")
	if err := CheckPrivateFile(f); err != nil {
		t.Fatalf("Users creating folders in an ancestor was refused: %v", err)
	}
	// ...but not in the directory holding the checked file.
	icacls(t, sub, "/grant", users+":(WD)")
	wantInsecure(t, CheckPrivateFile(f), sub)
}

func TestInheritOnlyIgnored(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	restrictToTrusted(t, sub)
	icacls(t, d, "/grant", users+":(OI)(CI)(IO)(M)")
	if err := CheckDir(sub); err != nil {
		t.Fatalf("an inherit-only ACE on the parent was counted: %v", err)
	}
}

func TestInheritableWriteOnCheckedDir(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "caches")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	restrictToTrusted(t, sub)
	f := filepath.Join(sub, "key")
	writeSecret(t, f)

	// Users may read what is created in the checked directory...
	icacls(t, sub, "/grant", users+":(OI)(CI)(IO)(RX)")
	if err := CheckDir(sub); err != nil {
		t.Fatalf("an inheritable read ACE on the checked directory was refused: %v", err)
	}
	// ...but not change it.
	icacls(t, sub, "/grant", users+":(OI)(CI)(IO)(M)")
	wantInsecure(t, CheckDir(sub), sub)
	// A file already there is checked by its own DACL.
	if err := CheckPrivateFile(f); err != nil {
		t.Fatalf("an inheritable ACE on the directory holding a file was counted: %v", err)
	}
}

func TestPrivateDir(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "caches")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		grant string
		ok    bool
	}{
		{"private", "", true},
		{"listable", ":(RX)", false},
		{"contents readable", ":(OI)(CI)(IO)(RX)", false},
		{"files readable", ":(OI)(IO)(R)", false},
		{"writable", ":(WD)", false},
		{"contents writable", ":(OI)(CI)(IO)(M)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			icacls(t, sub, "/reset")
			restrictToTrusted(t, sub)
			if tc.grant != "" {
				icacls(t, sub, "/grant", users+tc.grant)
			}
			err := CheckPrivateDir(sub)
			if !tc.ok {
				wantInsecure(t, err, sub)
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
	// Others may read the directories above it.
	icacls(t, sub, "/reset")
	restrictToTrusted(t, sub)
	icacls(t, d, "/grant", users+":(OI)(CI)(RX)")
	if err := CheckPrivateDir(sub); err != nil {
		t.Fatalf("a readable directory above it was refused: %v", err)
	}
}

func TestAncestorDir(t *testing.T) {
	d := trustedTempDir(t)
	icacls(t, d, "/grant", users+":(AD,WD)", users+":(OI)(CI)(IO)(M)")
	if err := CheckAncestorDir(d); err != nil {
		t.Fatalf("a directory others can create entries in was refused: %v", err)
	}
	wantInsecure(t, CheckDir(d), d)
	icacls(t, d, "/grant", users+":(DC)")
	wantInsecure(t, CheckAncestorDir(d), d)
}

func TestJunctionRefused(t *testing.T) {
	d := trustedTempDir(t)
	real := filepath.Join(d, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	restrictToTrusted(t, real)
	j := filepath.Join(d, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, real).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}
	wantInsecure(t, CheckDir(j), j)
}

func TestDescriptors(t *testing.T) {
	trustedSIDs, err := trusted()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		sddl      string
		forbidden uint32
		inherited uint32
		ok        bool
	}{
		{"private", "O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)", privateRights, 0, true},
		{"users read private", "O:BAD:P(A;;FA;;;SY)(A;;0x1200a9;;;BU)", privateRights, 0, false},
		{"users read file", "O:BAD:P(A;;FA;;;SY)(A;;0x1200a9;;;BU)", fileRights, 0, true},
		{"users generic write", "O:BAD:P(A;;FA;;;SY)(A;;GW;;;BU)", fileRights, 0, false},
		{"owned by users", "O:BUD:P(A;;FA;;;SY)", privateRights, 0, false},
		{"null dacl", "O:BAD:NO_ACCESS_CONTROL", ancestorDirRights, 0, false},
		{"drive root", "O:S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464D:PAI(A;;0x4;;;AU)(A;OICIIO;SDGXGWGR;;;AU)(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)", ancestorDirRights, 0, true},
		{"drive root as leaf", "O:BAD:PAI(A;;0x4;;;AU)(A;OICI;FA;;;SY)", leafDirRights, 0, false},
		// C:\ProgramData: Users may create entries and write attributes.
		{"programdata", "O:SYD:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICIIO;GA;;;CO)(A;OICI;0x1200a9;;;BU)(A;CI;0x116;;;BU)", ancestorDirRights, 0, true},
		{"programdata as leaf", "O:SYD:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICIIO;GA;;;CO)(A;OICI;0x1200a9;;;BU)(A;CI;0x116;;;BU)", leafDirRights, 0, false},
		{"deny ignored", "O:BAD:P(D;;FA;;;BU)(A;;FA;;;BU)", privateRights, 0, false},
		// An inheritable ACE matters only for what is created in the checked
		// directory, and only where inherited rights are being checked.
		{"inherited users modify", "O:BAD:P(A;OICI;FA;;;SY)(A;OICIIO;0x1301bf;;;BU)", leafDirRights, inheritedDirRights, false},
		{"inherited users modify ignored", "O:BAD:P(A;OICI;FA;;;SY)(A;OICIIO;0x1301bf;;;BU)", leafDirRights, 0, true},
		{"inherited users generic write", "O:BAD:P(A;OICI;FA;;;SY)(A;OICIIO;GW;;;BU)", leafDirRights, inheritedDirRights, false},
		{"inherited users read", "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BU)", leafDirRights, inheritedDirRights, true},
		{"inherited creator owner", "O:BAD:P(A;OICI;FA;;;SY)(A;OICIIO;GA;;;CO)", leafDirRights, inheritedDirRights, true},
		{"inherited to files only", "O:BAD:P(A;OICI;FA;;;SY)(A;OIIO;0x1301bf;;;BU)", leafDirRights, inheritedDirRights, false},
		{"inherited to subdirectories only", "O:BAD:P(A;OICI;FA;;;SY)(A;CIIO;0x1301bf;;;BU)", leafDirRights, inheritedDirRights, false},
		{"inherited to children only", "O:BAD:P(A;OICI;FA;;;SY)(A;OICINPIO;0x1301bf;;;BU)", leafDirRights, inheritedDirRights, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sd, err := windows.SecurityDescriptorFromString(tc.sddl)
			if err != nil {
				t.Fatal(err)
			}
			err = checkDescriptor("test", sd, tc.forbidden, tc.inherited, trustedSIDs)
			if tc.ok && err != nil {
				t.Fatalf("rejected: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// A file's permissions belong to the file, not its name, so another name for
// it grants nothing, and refusing one would let a task that can create one
// (as on macOS) stop the worker starting.
func TestTrustedHardLinkAllowed(t *testing.T) {
	d := trustedTempDir(t)
	f := filepath.Join(d, "key")
	writeSecret(t, f)
	if err := os.Link(f, filepath.Join(d, "other")); err != nil {
		t.Fatal(err)
	}
	if err := CheckPrivateFile(f); err != nil {
		t.Fatalf("a second name was refused: %v", err)
	}
}

// letOthersCreate lets Users create folders in dir, as C:\ does.
func letOthersCreate(t *testing.T, dir string) {
	t.Helper()
	icacls(t, dir, "/grant", users+":(AD)")
}
