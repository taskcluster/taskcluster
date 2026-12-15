package cfg

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/perms"
	"github.com/taskcluster/taskcluster/v119/tools/worker-runner/trust"
	"go.yaml.in/yaml/v3"
)

// RunnerConfig defines the configuration for taskcluster-worker-starter.  See the usage
// string for field descriptions
type RunnerConfig struct {
	Provider             ProviderConfig             `yaml:"provider"`
	WorkerImplementation WorkerImplementationConfig `yaml:"worker"`
	WorkerConfig         *WorkerConfig              `yaml:"workerConfig"`
	Logging              *LoggingConfig             `yaml:"logging"`
	GetSecrets           bool                       `yaml:"getSecrets"`
	CacheOverRestarts    string                     `yaml:"cacheOverRestarts"`
}

// LoadRunnerConfig loads a worker-runner configuration file.
//
// The runner config may contain credentials (for example, the staticSecret
// used by the static provider to prove worker identity), and decides which
// worker is started, so it is only read if nobody else can read or change it,
// or the directories holding it. When worker-runner isn't privileged, and so
// doesn't run the trust checks, the file must still be private to its owner.
func LoadRunnerConfig(filename string) (*RunnerConfig, error) {
	data, err := readRunnerConfig(filename)
	if err != nil {
		return nil, err
	}
	var runnercfg RunnerConfig

	// set nonzero defaults
	runnercfg.GetSecrets = true

	err = yaml.Unmarshal(data, &runnercfg)
	if err != nil {
		return nil, err
	}
	return &runnercfg, nil
}

func readRunnerConfig(filename string) ([]byte, error) {
	if trust.Disabled {
		return perms.ReadPrivateFile(filename)
	}
	if err := trust.CheckPrivateFile(filename); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, fmt.Errorf("runner config must be readable and changeable only by root or administrators: %w", err)
	}
	return os.ReadFile(filename)
}
