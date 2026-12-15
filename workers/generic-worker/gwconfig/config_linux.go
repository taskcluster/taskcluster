package gwconfig

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/taskcluster/taskcluster/v120/tools/d2g"
)

type PublicPlatformConfig struct {
	D2GConfig                        d2g.Config `json:"d2gConfig"`
	DisableNativePayloads            bool       `json:"disableNativePayloads"`
	DockerExecutable                 string     `json:"dockerExecutable"`
	EnableLoopbackAudio              bool       `json:"enableLoopbackAudio"`
	EnableLoopbackVideo              bool       `json:"enableLoopbackVideo"`
	LoopbackAudioDeviceNumber        uint8      `json:"loopbackAudioDeviceNumber"`
	LoopbackVideoDeviceNumber        uint8      `json:"loopbackVideoDeviceNumber"`
	RequiredDockerDiskSpaceMegabytes uint       `json:"requiredDockerDiskSpaceMegabytes"`
}

func DefaultPublicPlatformConfig() *PublicPlatformConfig {
	return &PublicPlatformConfig{
		D2GConfig: d2g.Config{
			EnableD2G:             false,
			AllowChainOfTrust:     true,
			AllowDisableSeccomp:   true,
			AllowGPUs:             false,
			AllowHostSharedMemory: true,
			AllowInteractive:      true,
			AllowKVM:              true,
			AllowLoopbackAudio:    true,
			AllowLoopbackVideo:    true,
			AllowPrivileged:       true,
			AllowPtrace:           true,
			AllowTaskclusterProxy: true,
			GPUs:                  "all",
			LogTranslation:        true,
		},
		DisableNativePayloads:     false,
		EnableLoopbackAudio:       true,
		EnableLoopbackVideo:       true,
		LoopbackAudioDeviceNumber: 16,
		LoopbackVideoDeviceNumber: 0,
	}
}

func (c *PublicPlatformConfig) D2GEnabled() bool {
	return c.D2GConfig.EnableD2G
}

// DockerPath returns the docker client that the worker runs.
func (c *PublicPlatformConfig) DockerPath() string {
	return c.DockerExecutable
}

// SetDockerPath sets the docker client that the worker runs.
func (c *PublicPlatformConfig) SetDockerPath(path string) {
	c.DockerExecutable = path
}

// Helper method used to enable D2G during testing. If dockerExecutable isn't
// set, it is set to the absolute path of docker found in PATH.
func (c *PublicPlatformConfig) EnableD2G(t *testing.T) {
	t.Helper()
	c.D2GConfig.EnableD2G = true
	if c.DockerExecutable == "" {
		if path, err := exec.LookPath("docker"); err == nil {
			if abs, err := filepath.Abs(path); err == nil {
				c.DockerExecutable = abs
			}
		}
	}
}

func (c *PublicPlatformConfig) NativePayloadsDisabled() bool {
	return c.DisableNativePayloads
}
