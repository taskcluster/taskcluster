package fileutil

import (
	"os"
	"testing"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/host"
	"golang.org/x/sys/windows"
)

func makeReadableByEveryone(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatalf("Could not create %v: %v", path, err)
	}
	// *S-1-1-0 is the Everyone group
	if err := host.Run(host.SystemProgram("icacls.exe"), path, "/grant", "*S-1-1-0:(R)"); err != nil {
		t.Fatalf("Could not grant Everyone read access to %v: %v", path, err)
	}
}

// assertPrivate checks that path has the security descriptor SecureFiles
// gives it: owned by the Administrators group, with a protected DACL granting
// full control to that group and nothing to anyone else.
func assertPrivate(t *testing.T, path string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("Could not read the security descriptor of %v: %v", path, err)
	}
	const expected = "O:BAD:P(A;;FA;;;BA)"
	if sddl := sd.String(); sddl != expected {
		t.Errorf("Security descriptor of %v is %q, expected %q", path, sddl, expected)
	}
}
