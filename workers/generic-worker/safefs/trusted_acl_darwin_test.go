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

func TestTrustedInheritOnlyACLAllowed(t *testing.T) {
	d := trustedTempDir(t)
	sub := filepath.Join(d, "keys")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	chmodACL(t, sub, "everyone allow read,file_inherit,only_inherit")
	if err := CheckDir(sub); err != nil {
		t.Fatalf("an inherit-only ACL entry was refused: %v", err)
	}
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
