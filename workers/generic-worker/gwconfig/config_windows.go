package gwconfig

import "testing"

type PublicPlatformConfig struct {
	EnableRDP                bool `json:"enableRDP"`
	EnableRunAsAdministrator bool `json:"enableRunAsAdministrator"`
}

func DefaultPublicPlatformConfig() *PublicPlatformConfig {
	return &PublicPlatformConfig{
		EnableRDP:                true,
		EnableRunAsAdministrator: true,
	}
}

func (c *PublicPlatformConfig) D2GEnabled() bool {
	return false
}

// Helper method used to enable D2G
// during testing. Does nothing on Windows.
func (c *PublicPlatformConfig) EnableD2G(t *testing.T) {
	t.Helper()
}

// DockerPath returns the docker client that the worker runs. D2G is only
// supported on Linux.
func (c *PublicPlatformConfig) DockerPath() string {
	return ""
}

// SetDockerPath does nothing, since D2G is only supported on Linux.
func (c *PublicPlatformConfig) SetDockerPath(path string) {
}

func (c *PublicPlatformConfig) NativePayloadsDisabled() bool {
	return false
}
