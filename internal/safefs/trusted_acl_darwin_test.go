package safefs

import (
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
