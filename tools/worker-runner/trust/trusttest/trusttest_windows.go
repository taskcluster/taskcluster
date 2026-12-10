package trusttest

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// Users, as granted by icacls.
const users = "*S-1-5-32-545"

// Restrict gives only SYSTEM, Administrators and the current user access to
// path.
func Restrict(t *testing.T, path string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	icacls(t, path, "/inheritance:r", "/grant:r",
		"*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F", "*"+user.User.Sid.String()+":(OI)(CI)F")
}

// LetOthersWrite lets Users change path.
func LetOthersWrite(t *testing.T, path string) {
	t.Helper()
	icacls(t, path, "/grant", users+":(M)")
}

// LetOthersRead lets Users read path.
func LetOthersRead(t *testing.T, path string) {
	t.Helper()
	icacls(t, path, "/grant", users+":(RX)")
}

func icacls(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("icacls", args...).CombinedOutput(); err != nil {
		t.Fatalf("icacls %v: %v\n%s", args, err, out)
	}
}
