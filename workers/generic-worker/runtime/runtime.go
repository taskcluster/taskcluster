package runtime

import (
	"crypto/rand"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// Uses crypto/rand.Text, which returns [A-Z2-7] characters, to avoid strange
// escaping problems that could potentially affect security. Prefixed with
// `pWd0_` to ensure password contains a special character (_), lowercase and
// uppercase letters, and a number. This is useful if the OS has a strict
// password policy requiring all of these. The total password length is at
// least 31 characters (at least 26 of which are random), which should not be
// too long for the OS. The random base32 characters provide at least 128 bits
// of randomness.
func GeneratePassword() string {
	return "pWd0_" + rand.Text()
}

// GenericWorkerBinary returns the absolute path of the generic-worker
// executable.
func GenericWorkerBinary() string {
	// When running tests, the current executable is the test binary, so use
	// the installed generic-worker instead. This hack will go if we can
	// impersonate the logged on user.
	if testing.Testing() {
		gopath := os.Getenv("GOPATH")
		if gopath == "" {
			// go's default GOPATH
			home, err := os.UserHomeDir()
			if err != nil {
				log.Fatalf("cannot determine GOPATH: %v", err)
			}
			gopath = filepath.Join(home, "go")
		}
		exe := filepath.Join(gopath, "bin", "generic-worker")
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		return exe
	}
	return genericWorkerExecutable()
}

// genericWorkerExecutable is the absolute path of the running executable,
// rather than os.Args[0], which may be a bare name or relative path.
var genericWorkerExecutable = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("cannot determine path of generic-worker executable: %v", err)
	}
	return exe
})
