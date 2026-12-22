package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/files"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/logging"
	loggingCommon "github.com/taskcluster/taskcluster/v120/tools/worker-runner/logging/logging"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/run"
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

	err := os.WriteFile(configPath, []byte(configData), 0600)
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

	err := os.WriteFile(configPath, []byte(`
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
`), 0600)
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

	err := os.WriteFile(configPath, fmt.Appendf(nil, `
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
`, cachePath), 0600)
	require.NoError(t, err)

	run, err := Run(configPath)
	require.NoError(t, err)

	require.Equal(t, true, run.WorkerConfig.MustGet("fromFirstRun"))

	cache, _ := os.ReadFile(cachePath)
	fmt.Printf("cache: %s", cache)

	// slightly different config this time, omitting `fromFirstRun`:
	err = os.WriteFile(configPath, fmt.Appendf(nil, `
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
`, cachePath), 0600)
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
