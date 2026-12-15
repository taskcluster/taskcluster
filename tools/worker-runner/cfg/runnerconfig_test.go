package cfg

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/perms"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/trust/trusttest"
)

// copyTestConfigToTempFile copies the checked-in test-config.yml into dir,
// readable only by the current user (with an owner-only DACL on Windows, as
// perms.ReadPrivateFile requires when the trust checks are off).
func copyTestConfigToTempFile(t *testing.T, dir string) string {
	t.Helper()
	_, sourceFilename, _, _ := runtime.Caller(0)
	src := path.Join(path.Dir(sourceFilename), "test-config.yml")
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	dst := filepath.Join(dir, "runner.yml")
	require.NoError(t, perms.WritePrivateFile(dst, data))
	return dst
}

func TestLoadConfig(t *testing.T) {
	cfgPath := copyTestConfigToTempFile(t, t.TempDir())

	runnercfg, err := LoadRunnerConfig(cfgPath)
	if err != nil {
		t.Fatalf("failed to load: %s", err)
	}

	assert.Equal(t, "ec2", runnercfg.Provider.ProviderType, "should read providerType correctly")
	assert.Equal(t, 10.0, runnercfg.WorkerConfig.MustGet("x"), "should read workerConfig correctly")
	assert.Equal(t, true, runnercfg.GetSecrets, "getSecrets should default to true")
}

func TestLoadConfigRefusesConfigOthersCanRead(t *testing.T) {
	cfgPath := copyTestConfigToTempFile(t, trusttest.Dir(t))
	_, err := LoadRunnerConfig(cfgPath)
	require.NoError(t, err)

	trusttest.LetOthersRead(t, cfgPath)
	before, err := os.Stat(cfgPath)
	require.NoError(t, err)

	_, err = LoadRunnerConfig(cfgPath)
	require.ErrorContains(t, err, cfgPath)

	// the file is left as it was
	after, err := os.Stat(cfgPath)
	require.NoError(t, err)
	require.Equal(t, before.Mode(), after.Mode())
}

func TestLoadConfigRefusesConfigInDirOthersCanChange(t *testing.T) {
	dir := filepath.Join(trusttest.Dir(t), "config")
	require.NoError(t, os.Mkdir(dir, 0o700))
	trusttest.Restrict(t, dir)
	cfgPath := copyTestConfigToTempFile(t, dir)
	trusttest.LetOthersWrite(t, dir)

	_, err := LoadRunnerConfig(cfgPath)
	require.ErrorContains(t, err, dir)
}

// When worker-runner isn't privileged the trust checks are off, but a runner
// config that others can read is still refused.
func TestLoadConfigUnprivilegedRefusesConfigOthersCanRead(t *testing.T) {
	cfgPath := copyTestConfigToTempFile(t, t.TempDir())
	trusttest.LetOthersRead(t, cfgPath)

	_, err := LoadRunnerConfig(cfgPath)
	require.ErrorContains(t, err, cfgPath)
}

func TestLoadConfigMissing(t *testing.T) {
	trusttest.Enable(t)
	cfgPath := filepath.Join(trusttest.Dir(t), "runner.yml")

	_, err := LoadRunnerConfig(cfgPath)
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.NotContains(t, err.Error(), "must be readable")
}
