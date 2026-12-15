package secrets

import (
	"testing"

	"github.com/stretchr/testify/assert"
	tcclient "github.com/taskcluster/taskcluster/v120/clients/client-go"
	"github.com/taskcluster/taskcluster/v120/clients/client-go/tcsecrets"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/cfg"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/files"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/run"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/tc"
)

func setup(t *testing.T) (*cfg.RunnerConfig, *run.State) {
	t.Helper()
	tc.FakeSecretsReset()

	runnerWorkerConfig := cfg.NewWorkerConfig()
	runnerWorkerConfig, err := runnerWorkerConfig.Set("from-secret", false) // overridden
	assert.NoError(t, err, "setting config")
	runnerWorkerConfig, err = runnerWorkerConfig.Set("from-runner-cfg", true)
	assert.NoError(t, err, "setting config")
	runnercfg := &cfg.RunnerConfig{
		Provider: cfg.ProviderConfig{
			ProviderType: "dummy",
		},
		WorkerImplementation: cfg.WorkerImplementationConfig{
			Implementation: "whatever",
		},
		WorkerConfig: runnerWorkerConfig,
	}
	state := &run.State{
		RootURL:      "https://tc.example.com",
		Credentials:  tcclient.Credentials{ClientID: "cli"},
		WorkerPoolID: "pp/wt",
		WorkerConfig: runnercfg.WorkerConfig,
	}
	return runnercfg, state
}

func TestGetSecretLegacyFormat(t *testing.T) {
	runnercfg, state := setup(t)

	tc.FakeSecretsCreateSecret("worker-pool:pp/wt", &tcsecrets.Secret{
		Secret: []byte(`{"from-secret": true}`),
	})

	err := configureRun(runnercfg, state, tc.FakeSecretsClientFactory)
	assert.NoError(t, err, "expected great success")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-runner-cfg"), "value for from-runner-cfg")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-secret"), "value for from-secret")
}

func TestGetSecretLegacyInsuffScopes(t *testing.T) {
	runnercfg, state := setup(t)

	tc.FakeSecretsCreateSecret("worker-type:pp/wt", nil) // meaning 403

	err := configureRun(runnercfg, state, tc.FakeSecretsClientFactory)
	assert.NoError(t, err, "expected great success")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-runner-cfg"), "value for from-runner-cfg")
	assert.Equal(t, false, state.WorkerConfig.MustGet("from-secret"), "value for from-secret")
}

func TestGetSecretLegacyName(t *testing.T) {
	runnercfg, state := setup(t)

	tc.FakeSecretsCreateSecret("worker-type:pp/wt", &tcsecrets.Secret{
		Secret: []byte(`{"config": {"from-secret": true}}`),
	})

	err := configureRun(runnercfg, state, tc.FakeSecretsClientFactory)
	assert.NoError(t, err, "expected great success")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-runner-cfg"), "value for from-runner-cfg")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-secret"), "value for from-secret")
}

func TestGetSecretConfigFilesFormat(t *testing.T) {
	runnercfg, state := setup(t)

	tc.FakeSecretsCreateSecret("worker-pool:pp/wt", &tcsecrets.Secret{
		Secret: []byte(`{"config": {"from-secret": true}}`),
	})

	err := configureRun(runnercfg, state, tc.FakeSecretsClientFactory)
	assert.NoError(t, err, "expected great success")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-runner-cfg"), "value for from-runner-cfg")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-secret"), "value for from-secret")
}

func TestGetSecretFiles(t *testing.T) {
	runnercfg, state := setup(t)

	tc.FakeSecretsCreateSecret("worker-pool:pp/wt", &tcsecrets.Secret{
		Secret: []byte(`{"config": {"from-secret": true}, "files": [{"description": "a file", "path": "/a/file", "content": "aGk=", "encoding": "base64", "format": "file"}]}`),
	})

	err := configureRun(runnercfg, state, tc.FakeSecretsClientFactory)
	assert.NoError(t, err, "expected great success")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-secret"), "value for from-secret")
	assert.Equal(t, []files.File{{
		Description: "a file",
		Path:        "/a/file",
		Content:     "aGk=",
		Encoding:    "base64",
		Format:      "file",
	}}, state.Files)
}

func TestGetSecretFilesIgnoredInLegacyFormat(t *testing.T) {
	runnercfg, state := setup(t)

	// an unknown property means this is treated as a legacy secret, so its
	// "files" are configuration, not files to write
	tc.FakeSecretsCreateSecret("worker-pool:pp/wt", &tcsecrets.Secret{
		Secret: []byte(`{"config": {}, "files": [{"description": "a file", "path": "/a/file", "content": "aGk=", "encoding": "base64", "format": "file", "mode": "0755"}]}`),
	})

	err := configureRun(runnercfg, state, tc.FakeSecretsClientFactory)
	assert.NoError(t, err, "expected great success")
	assert.Empty(t, state.Files)
}

func TestGetSecretNotFound(t *testing.T) {
	runnercfg, state := setup(t)

	err := configureRun(runnercfg, state, tc.FakeSecretsClientFactory)
	assert.NoError(t, err, "expected great success")
	assert.Equal(t, true, state.WorkerConfig.MustGet("from-runner-cfg"), "value for from-runner-cfg")
	assert.Equal(t, false, state.WorkerConfig.MustGet("from-secret"), "value for from-secret (not found)")
}
