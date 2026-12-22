//go:build multiuser

package main

import (
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/taskcluster/taskcluster/v120/clients/client-go/tcqueue"
	"github.com/taskcluster/taskcluster/v120/internal/safefs"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
	gwruntime "github.com/taskcluster/taskcluster/v120/workers/generic-worker/runtime"
)

func expectChainOfTrustKeyNotSecureMessage(t *testing.T, td *tcqueue.TaskDefinitionRequest, payload GenericWorkerPayload) {
	t.Helper()
	taskID := submitAndAssert(t, td, payload, "exception", "malformed-payload")

	expectedArtifacts := ExpectedArtifacts{
		"public/logs/live_backing.log": {
			Extracts: []string{
				ChainOfTrustKeyNotSecureMessage,
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
		},
		"public/logs/live.log": {
			Extracts: []string{
				ChainOfTrustKeyNotSecureMessage,
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
		},
	}

	expectedArtifacts.Validate(t, taskID, 0)
}

func engineTestSetup(t *testing.T, testConfig *gwconfig.Config) {
	t.Helper()
	// macOS CI tests do not run in headless in order to exercise the launch agent as much as possible
	testConfig.HeadlessTasks = (runtime.GOOS != "darwin")
	testConfig.EnableRunTaskAsCurrentUser = true
	testConfig.EnableD2G(t)
	testConfig.DockerExecutable = dockerExecutableForTests()
	testConfig.Ed25519SigningKeyLocation = copyTestKey(t, filepath.Join(testdataDir, "ed25519_private_key"), trustedKeysDir(t))
	// The multiuser engine runs these by absolute path only.
	testConfig.LiveLogExecutable = absExecutable(t, "livelog")
	testConfig.TaskclusterProxyExecutable = absExecutable(t, "taskcluster-proxy")

	// Set runningTests for both paths so the worker updates global taskContext
	runningTests = true

	if os.Getenv("GW_IN_DOCKER") == "1" {
		// In Docker, exercise the real headless user creation path.
		// CreateTaskContext will see GW_IN_DOCKER and skip the next-task-user.json shortcut.
		// Create a temporary user for tests that directly access taskContext
		// without going through RunWorker().
		taskDirName := fmt.Sprintf("task_%d", time.Now().UnixNano())
		if len(taskDirName) > 20 {
			taskDirName = taskDirName[:20]
		}
		taskUser := &gwruntime.OSUser{
			Name:     taskDirName,
			Password: gwruntime.GeneratePassword(),
		}
		err := taskUser.CreateNew(false)
		if err != nil {
			t.Fatalf("Could not create test user: %v", err)
		}
		taskContext = &TaskContext{
			User:                 taskUser,
			TaskDir:              testdataDir,
			ReservedArtifactsDir: testdataDir,
		}
		return
	}

	// Needed for tests that don't call RunWorker()
	// but test methods/functions directly
	taskUserCredentials, err := StoredUserCredentials(filepath.Join(cwd, "next-task-user.json"))
	if err != nil {
		t.Fatalf("Could not fetch task user credentials: %v", err)
	}
	taskContext = &TaskContext{
		User:                 taskUserCredentials,
		TaskDir:              testdataDir,
		ReservedArtifactsDir: testdataDir,
	}
}

// absExecutable returns the absolute path of the named program, found in PATH,
// or else where go install puts it.
func absExecutable(t *testing.T, name string) string {
	t.Helper()
	if path, err := exec.LookPath(name); err == nil {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(build.Default.GOPATH, "bin", name)
}

// trustedKeysDir returns a new directory for Chain of Trust keys that passes
// the worker's checks. The checkout and t.TempDir() can't be used: tests run
// as root or SYSTEM while the checkout belongs to the task user, and /tmp is
// world writable. So the directory is created private, in the first of a few
// candidate locations whose ancestors are trusted.
func trustedKeysDir(t *testing.T) string {
	t.Helper()
	var bases []string
	bases = append(bases, os.TempDir())
	if home, err := os.UserHomeDir(); err == nil {
		bases = append(bases, home)
	}
	if runtime.GOOS != "windows" {
		// Root's home, since tests run as root with HOME set to the task
		// user's, and / is read-only on macOS.
		bases = append(bases, "/var/root", "/root")
	}
	bases = append(bases, string(filepath.Separator), cwd)
	var problems []string
	for _, base := range bases {
		base, err := filepath.Abs(base)
		if err != nil {
			continue
		}
		dir := filepath.Join(base, fmt.Sprintf("gw-test-keys-%d", time.Now().UnixNano()))
		if err := mkdirPrivate(dir); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		if err := safefs.CheckDir(dir); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		return dir
	}
	t.Fatalf("Could not create a trusted directory for Chain of Trust test keys: %v", problems)
	return ""
}

// copyTestKey copies a private key into dir, private, and returns its path.
func copyTestKey(t *testing.T, src, dir string) string {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, filepath.Base(src))
	if err := writePrivateFile(dst, data, true); err != nil {
		t.Fatal(err)
	}
	return dst
}

// keysTestDir returns a directory for the key generator tests.
func keysTestDir(t *testing.T) string {
	t.Helper()
	return trustedKeysDir(t)
}
