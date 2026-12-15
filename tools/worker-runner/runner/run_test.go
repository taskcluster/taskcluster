package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/files"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/logging"
	loggingCommon "github.com/taskcluster/taskcluster/v120/tools/worker-runner/logging/logging"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/perms"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/run"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/trust/trusttest"
)

func buildFakeGenericWorker(workerPath string) error {
	cmd := exec.Command("go")
	// fake.go just exits 0
	cmd.Args = append(cmd.Args, "build", "-o", workerPath, "../worker/genericworker/fake")
	return cmd.Run()
}

var oldLoggingDestination loggingCommon.Logger

func setupLogging() *logging.TestLogDestination {
	oldLoggingDestination = logging.Destination
	dest := &logging.TestLogDestination{}
	logging.Destination = dest
	return dest
}

func teardownLogging() {
	logging.Destination = oldLoggingDestination
}

func TestFakeGenericWorker(t *testing.T) {
	loggingDestination := setupLogging()
	defer teardownLogging()

	dir := t.TempDir()
	workerPath := filepath.Join(dir, "fake.exe")
	configPath := filepath.Join(dir, "runner.yaml")
	workerConfigPath := filepath.Join(dir, "worker.yaml")

	require.NoError(t, buildFakeGenericWorker(workerPath))

	configData := fmt.Sprintf(`
provider:
  providerType: standalone
  rootURL: https://tc.example.com
  clientID: fake
  accessToken: fake
  workerPoolID: pp/ww
  workerGroup: wg
  workerID: wi
getSecrets: false
worker:
  implementation: generic-worker
  configPath: %s
  path: %s
`, workerConfigPath, workerPath)

	err := perms.WritePrivateFile(configPath, []byte(configData))
	require.NoError(t, err)

	// checks exit code of running fake worker
	_, err = Run(configPath)
	require.NoError(t, err)

	require.Equal(t, []map[string]any{
		{"conversationLevel": "low", "textPayload": "workin hard or hardly workin, amirite?"},
	}, loggingDestination.Messages())

	// sleep a short bit to let NTFS figure out that fake.exe isn't in use anymore
	// and it's safe to delete
	if runtime.GOOS == "windows" {
		time.Sleep(5 * time.Second)
	}
}

func TestDummy(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "runner.yaml")

	err := perms.WritePrivateFile(configPath, []byte(`
provider:
  providerType: standalone
  rootURL: https://tc.example.com
  clientID: fake
  accessToken: fake
  workerPoolID: pp/ww
  workerGroup: wg
  workerID: wi
getSecrets: false
worker:
  implementation: dummy
`))
	require.NoError(t, err)

	run, err := Run(configPath)
	require.NoError(t, err)

	// spot-check some run values; the main point here is that
	// an error does not occur
	require.Equal(t, "https://tc.example.com", run.RootURL)
	require.Equal(t, "fake", run.Credentials.ClientID)
	require.Equal(t, "pp/ww", run.WorkerPoolID)
}

func TestDummyCached(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "runner.yaml")
	cachePath := filepath.Join(dir, "cache.json")

	err := perms.WritePrivateFile(configPath, fmt.Appendf(nil, `
provider:
  providerType: standalone
  rootURL: https://tc.example.com
  clientID: fake
  accessToken: fake
  workerPoolID: pp/ww
  workerGroup: wg
  workerID: wi
getSecrets: false
cacheOverRestarts: %s
workerConfig:
  fromFirstRun: true
worker:
  implementation: dummy
`, cachePath))
	require.NoError(t, err)

	run, err := Run(configPath)
	require.NoError(t, err)

	require.Equal(t, true, run.WorkerConfig.MustGet("fromFirstRun"))

	cache, _ := os.ReadFile(cachePath)
	fmt.Printf("cache: %s", cache)

	// slightly different config this time, omitting `fromFirstRun`:
	err = perms.WritePrivateFile(configPath, fmt.Appendf(nil, `
provider:
  providerType: standalone
  rootURL: https://tc.example.com
  clientID: fake
  accessToken: fake
  workerPoolID: pp/ww
  workerGroup: wg
  workerID: wi
getSecrets: false
cacheOverRestarts: %s
worker:
  implementation: dummy
`, cachePath))
	require.NoError(t, err)

	run, err = Run(configPath)
	require.NoError(t, err)

	require.Equal(t, true, run.WorkerConfig.MustGet("fromFirstRun"))
}

func TestExtractFilesAndCache(t *testing.T) {
	dir := t.TempDir()
	cachePath := filepath.Join(dir, "cache.json")
	filePath := filepath.Join(dir, "greeting")
	state := &run.State{Files: []files.File{{
		Description: "greeting",
		Path:        filePath,
		Content:     "aGk=",
		Encoding:    "base64",
		Format:      "file",
	}}}

	require.NoError(t, extractFilesAndCache(state, cachePath))
	require.FileExists(t, filePath)
	require.FileExists(t, cachePath)
}

func TestExtractFilesAndCacheDoesNotCacheAfterFailure(t *testing.T) {
	dir := t.TempDir()
	cachePath := filepath.Join(dir, "cache.json")
	state := &run.State{Files: []files.File{{
		Description: "bad",
		Path:        filepath.Join(dir, "bad"),
		Content:     "aGk=",
		Encoding:    "base64",
		Format:      "no-such-format",
	}}}

	require.Error(t, extractFilesAndCache(state, cachePath))
	require.NoFileExists(t, cachePath)
}

// writeTrustedFakeSetup builds the fake generic-worker and writes a runner
// config, all in a directory that passes the trust checks.
func writeTrustedFakeSetup(t *testing.T) (dir, configPath, workerPath string) {
	t.Helper()
	dir = trusttest.Dir(t)
	workerPath = filepath.Join(dir, "fake.exe")
	configPath = filepath.Join(dir, "runner.yaml")
	require.NoError(t, buildFakeGenericWorker(workerPath))
	trusttest.Restrict(t, workerPath)
	require.NoError(t, os.Chmod(workerPath, 0o700))
	require.NoError(t, os.WriteFile(configPath, fmt.Appendf(nil, `
provider:
  providerType: standalone
  rootURL: https://tc.example.com
  clientID: fake
  accessToken: fake
  workerPoolID: pp/ww
  workerGroup: wg
  workerID: wi
getSecrets: false
cacheOverRestarts: %s
worker:
  implementation: generic-worker
  configPath: %s
  path: %s
`, filepath.Join(dir, "cache.json"), filepath.Join(dir, "worker.yaml"), workerPath), 0o600))
	trusttest.Restrict(t, configPath)
	return
}

// setPath sets PATH, which Run also checks, to dirs, since the test's own
// PATH may include directories the checks would reject. Call it just before
// Run: on Windows, trusttest needs PATH to find icacls.
func setPath(t *testing.T, dirs ...string) {
	t.Helper()
	t.Setenv("PATH", strings.Join(dirs, string(os.PathListSeparator)))
}

func TestFakeGenericWorkerTrusted(t *testing.T) {
	dir, configPath, workerPath := writeTrustedFakeSetup(t)
	// the fake generic-worker binary stands in for worker-runner's own
	trusttest.SetExecutable(t, workerPath)

	setPath(t, dir, filepath.Join(dir, "missing"))
	_, err := Run(configPath)
	require.NoError(t, err)
	if runtime.GOOS == "windows" {
		time.Sleep(5 * time.Second)
	}
}

func TestRunRefusesExecutableOthersCanChange(t *testing.T) {
	dir, configPath, _ := writeTrustedFakeSetup(t)
	runnerPath := filepath.Join(dir, "start-worker.exe")
	require.NoError(t, os.WriteFile(runnerPath, []byte{}, 0o700))
	trusttest.Restrict(t, runnerPath)
	require.NoError(t, os.Chmod(runnerPath, 0o700))
	trusttest.LetOthersWrite(t, runnerPath)
	trusttest.SetExecutable(t, runnerPath)

	setPath(t, dir)
	_, err := Run(configPath)
	require.ErrorContains(t, err, runnerPath)
	_, statErr := os.Stat(filepath.Join(dir, "worker.yaml"))
	require.True(t, os.IsNotExist(statErr), "generic-worker config should not be written")
}

func TestRunRefusesPathOthersCanChange(t *testing.T) {
	dir, configPath, workerPath := writeTrustedFakeSetup(t)
	trusttest.SetExecutable(t, workerPath)
	bin := filepath.Join(dir, "bin")
	require.NoError(t, os.Mkdir(bin, 0o700))
	trusttest.Restrict(t, bin)
	trusttest.LetOthersWrite(t, bin)

	setPath(t, dir, bin)
	_, err := Run(configPath)
	require.ErrorContains(t, err, bin)
	_, statErr := os.Stat(filepath.Join(dir, "worker.yaml"))
	require.True(t, os.IsNotExist(statErr), "generic-worker config should not be written")
}

// The worker's files are checked before anything else happens (registering,
// fetching secrets, writing the cache), so a host that would refuse to start
// generic-worker doesn't register first.
func TestRunChecksWorkerBeforeRegistering(t *testing.T) {
	dir, configPath, workerPath := writeTrustedFakeSetup(t)
	runnerPath := filepath.Join(dir, "start-worker.exe")
	require.NoError(t, os.WriteFile(runnerPath, []byte{}, 0o700))
	trusttest.Restrict(t, runnerPath)
	require.NoError(t, os.Chmod(runnerPath, 0o700))
	trusttest.SetExecutable(t, runnerPath)
	trusttest.LetOthersWrite(t, workerPath)

	setPath(t, dir)
	_, err := Run(configPath)
	require.ErrorContains(t, err, workerPath)
	_, statErr := os.Stat(filepath.Join(dir, "cache.json"))
	require.True(t, os.IsNotExist(statErr), "cache should not be written")
}
