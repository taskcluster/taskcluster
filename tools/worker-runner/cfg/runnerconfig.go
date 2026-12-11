package cfg

import (
	"fmt"
	"os"

	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/trust"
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
// or the directories holding it.
func LoadRunnerConfig(filename string) (*RunnerConfig, error) {
	if err := trust.CheckPrivateFile(filename); err != nil {
		return nil, fmt.Errorf("runner config must be readable and changeable only by root or administrators: %w", err)
	}
	data, err := os.ReadFile(filename)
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
