package trusttest

import (
	"os"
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
	// Inheritance flags only make sense on directories; on a file, icacls
	// drops grants carrying them, leaving nobody any access.
	inherit := ""
	if fi, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if fi.IsDir() {
		inherit = "(OI)(CI)"
	}
	icacls(t, path, "/inheritance:r", "/grant:r",
		"*S-1-5-18:"+inherit+"F", "*S-1-5-32-544:"+inherit+"F", "*"+user.User.Sid.String()+":"+inherit+"F")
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
