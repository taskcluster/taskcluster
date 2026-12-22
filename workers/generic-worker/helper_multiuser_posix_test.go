//go:build multiuser && (darwin || linux)

package main

import (
	"os"
	"testing"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
)

func makeFileUnreachable(t *testing.T, path string) {
	t.Helper()
	err := os.Chmod(path, 0000)
	if err != nil {
		t.Fatalf("Failed to chmod %s: %v", path, err)
	}
}

// makeReadableByOthers lets every user read path.
func makeReadableByOthers(t *testing.T, path string) {
	t.Helper()
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatalf("Failed to chmod %s: %v", path, err)
	}
}

// makeWritableByOthers lets every user change path.
func makeWritableByOthers(t *testing.T, path string) {
	t.Helper()
	if err := os.Chmod(path, 0777); err != nil {
		t.Fatalf("Failed to chmod %s: %v", path, err)
	}
}

// newCommandAsTaskUser creates a command that runs as the task user.
func newCommandAsTaskUser(commandLine []string, workingDirectory string, env []string, pd *process.PlatformData) (*process.Command, error) {
	return process.NewCommand(commandLine, workingDirectory, env, pd)
}

// powerShellForTests is only used on Windows.
func powerShellForTests() string {
	panic("PowerShell is only available on Windows")
}
