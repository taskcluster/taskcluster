package gwconfig

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidatePortConfiguration(t *testing.T) {
	// Base config that should always pass validation (other than ports)
	baseConfig := func() *Config {
		return &Config{
			Capacity:                  1,
			EnableInteractive:         true,
			EnableLiveLog:             true,
			EnableTaskclusterProxy:    true,
			LiveLogPortBase:           60000,
			InteractivePort:           53000,
			TaskclusterProxyPort:      8080,
			CachesDir:                 "/tmp/caches",
			ClientID:                  "test-client",
			DownloadsDir:              "/tmp/downloads",
			Ed25519SigningKeyLocation: "/tmp/key",
			LiveLogExecutable:         "/usr/bin/livelog",
			ProvisionerID:             "test-provisioner",
			ReservedArtifactsDir:      "/tmp/reservedArtifacts",
			RootURL:                   "https://example.com",
			TasksDir:                  "/tmp/tasks",
			WorkerGroup:               "test-group",
			WorkerID:                  "test-worker",
			WorkerType:                "test-type",
			AccessToken:               "test-token",
		}
	}

	t.Run("capacity=1 still rejects colliding base ports", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 1
		// LiveLogPortBase and TaskclusterProxyPort both 8080 collide at
		// bind time even at capacity=1, so this must fail validation.
		c.LiveLogPortBase = 8080
		c.TaskclusterProxyPort = 8080
		err := c.ValidatePortConfiguration()
		require.Error(t, err)
		require.Contains(t, err.Error(), "port range overlap detected")
	})

	t.Run("capacity=1 with non-overlapping base ports passes", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 1
		c.LiveLogPortBase = 60000
		c.InteractivePort = 53000
		c.TaskclusterProxyPort = 8080
		err := c.ValidatePortConfiguration()
		require.NoError(t, err)
	})

	t.Run("non-overlapping ports pass", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 5
		c.LiveLogPortBase = 60000     // Uses 60000-60019 (5 slots * 4 ports)
		c.InteractivePort = 53000     // Uses 53000-53016
		c.TaskclusterProxyPort = 8080 // Uses 8080-8096
		err := c.ValidatePortConfiguration()
		require.NoError(t, err)
	})

	t.Run("overlapping LiveLog and Interactive fails", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 5
		c.LiveLogPortBase = 60000
		c.InteractivePort = 60010 // Overlaps with LiveLog range
		c.TaskclusterProxyPort = 8080
		err := c.ValidatePortConfiguration()
		require.Error(t, err)
		require.Contains(t, err.Error(), "port range overlap detected")
		require.Contains(t, err.Error(), "livelogPortBase")
		require.Contains(t, err.Error(), "interactivePort")
	})

	t.Run("overlapping LiveLog and TaskclusterProxy fails", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 3
		c.LiveLogPortBase = 8080
		c.InteractivePort = 53000
		c.TaskclusterProxyPort = 8085 // Overlaps with LiveLog range
		err := c.ValidatePortConfiguration()
		require.Error(t, err)
		require.Contains(t, err.Error(), "port range overlap detected")
	})

	t.Run("identical ports fail", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 2
		c.LiveLogPortBase = 8080
		c.InteractivePort = 8080
		c.TaskclusterProxyPort = 8080
		err := c.ValidatePortConfiguration()
		require.Error(t, err)
		require.Contains(t, err.Error(), "port range overlap detected")
	})

	t.Run("high capacity requires more spacing", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 10
		// With capacity 10, each port range spans 36 ports (9 slots * 4 offset)
		c.LiveLogPortBase = 60000 // 60000-60037
		c.InteractivePort = 60030 // 60030-60066 - overlaps!
		c.TaskclusterProxyPort = 8080
		err := c.ValidatePortConfiguration()
		require.Error(t, err)
		require.Contains(t, err.Error(), "port range overlap detected")
	})

	t.Run("disabled features are excluded", func(t *testing.T) {
		c := baseConfig()
		c.Capacity = 5
		c.EnableLiveLog = false
		// Overlaps with LiveLog range, but LiveLog is disabled so should pass.
		c.LiveLogPortBase = 60000
		c.InteractivePort = 60010
		c.TaskclusterProxyPort = 8080
		err := c.ValidatePortConfiguration()
		require.NoError(t, err)
	})
}

func TestValidateSigningKeyConfig(t *testing.T) {
	baseConfig := func() *Config {
		return &Config{
			Capacity:             1,
			LiveLogPortBase:      60000,
			InteractivePort:      53000,
			TaskclusterProxyPort: 8080,
			CachesDir:            "/tmp/caches",
			ClientID:             "test-client",
			DownloadsDir:         "/tmp/downloads",
			LiveLogExecutable:    "/usr/bin/livelog",
			ProvisionerID:        "test-provisioner",
			ReservedArtifactsDir: "/tmp/reservedArtifacts",
			RootURL:              "https://example.com",
			TasksDir:             "/tmp/tasks",
			WorkerGroup:          "test-group",
			WorkerID:             "test-worker",
			WorkerType:           "test-type",
			AccessToken:          "test-token",
			EnableChainOfTrust:   true,
		}
	}

	t.Run("neither ed25519SigningKeyLocation nor signingKeysDir", func(t *testing.T) {
		err := baseConfig().Validate()
		require.Error(t, err)
		require.Contains(t, err.Error(), `"ed25519SigningKeyLocation" or "signingKeysDir" must be defined`)
	})

	t.Run("ed25519SigningKeyLocation only", func(t *testing.T) {
		c := baseConfig()
		c.Ed25519SigningKeyLocation = "/tmp/key"
		require.NoError(t, c.Validate())
	})

	t.Run("signingKeysDir only", func(t *testing.T) {
		c := baseConfig()
		c.SigningKeysDir = "/tmp/keys"
		require.NoError(t, c.Validate())
	})

	t.Run("neither, with Chain of Trust disabled", func(t *testing.T) {
		c := baseConfig()
		c.EnableChainOfTrust = false
		require.NoError(t, c.Validate())
	})
}

func TestValidateExecutablesRequiredWhenEnabled(t *testing.T) {
	baseConfig := func() *Config {
		return &Config{
			Capacity:                  1,
			LiveLogPortBase:           60000,
			InteractivePort:           53000,
			TaskclusterProxyPort:      8080,
			CachesDir:                 "/tmp/caches",
			ClientID:                  "test-client",
			DownloadsDir:              "/tmp/downloads",
			Ed25519SigningKeyLocation: "/tmp/key",
			ProvisionerID:             "test-provisioner",
			ReservedArtifactsDir:      "/tmp/reservedArtifacts",
			RootURL:                   "https://example.com",
			TasksDir:                  "/tmp/tasks",
			WorkerGroup:               "test-group",
			WorkerID:                  "test-worker",
			WorkerType:                "test-type",
			AccessToken:               "test-token",
		}
	}

	t.Run("not required when disabled", func(t *testing.T) {
		require.NoError(t, baseConfig().Validate())
	})

	t.Run("livelogExecutable required when enableLiveLog", func(t *testing.T) {
		c := baseConfig()
		c.EnableLiveLog = true
		require.Equal(t, MissingConfigError{Setting: "livelogExecutable"}, c.Validate())
		c.LiveLogExecutable = "/usr/local/bin/livelog"
		require.NoError(t, c.Validate())
	})

	t.Run("taskclusterProxyExecutable required when enableTaskclusterProxy", func(t *testing.T) {
		c := baseConfig()
		c.EnableTaskclusterProxy = true
		require.Equal(t, MissingConfigError{Setting: "taskclusterProxyExecutable"}, c.Validate())
		c.TaskclusterProxyExecutable = "/usr/local/bin/taskcluster-proxy"
		require.NoError(t, c.Validate())
	})
}
