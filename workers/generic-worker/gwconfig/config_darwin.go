package gwconfig

import "testing"

type PublicPlatformConfig struct {
}

func DefaultPublicPlatformConfig() *PublicPlatformConfig {
	return &PublicPlatformConfig{}
}

func (c *PublicPlatformConfig) D2GEnabled() bool {
	return false
}

// Helper method used to enable D2G
// during testing. Does nothing on Darwin.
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
