//go:build multiuser

package main

import (
	"path/filepath"
	"testing"

	"github.com/taskcluster/taskcluster/v121/workers/generic-worker/gwconfig"
)

func TestValidateEngineConfigExecutables(t *testing.T) {
	saved := config
	t.Cleanup(func() { config = saved })
	abs := filepath.Join(cwd, "livelog")
	cases := []struct {
		name  string
		setup func(c *gwconfig.Config)
		ok    bool
	}{
		{"absolute paths", func(c *gwconfig.Config) {}, true},
		{"livelog missing", func(c *gwconfig.Config) { c.LiveLogExecutable = "" }, false},
		{"livelog bare name", func(c *gwconfig.Config) { c.LiveLogExecutable = "livelog" }, false},
		{"livelog relative", func(c *gwconfig.Config) { c.LiveLogExecutable = filepath.Join("bin", "livelog") }, false},
		{"livelog missing but disabled", func(c *gwconfig.Config) { c.LiveLogExecutable = ""; c.EnableLiveLog = false }, true},
		{"proxy missing", func(c *gwconfig.Config) { c.TaskclusterProxyExecutable = "" }, false},
		{"proxy bare name", func(c *gwconfig.Config) { c.TaskclusterProxyExecutable = "taskcluster-proxy" }, false},
		{"proxy missing but disabled", func(c *gwconfig.Config) { c.TaskclusterProxyExecutable = ""; c.EnableTaskclusterProxy = false }, true},
		{"runAfterUserCreation unset", func(c *gwconfig.Config) { c.RunAfterUserCreation = "" }, true},
		{"runAfterUserCreation bare name", func(c *gwconfig.Config) { c.RunAfterUserCreation = "init.cmd" }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config = &gwconfig.Config{}
			config.Capacity = 1
			config.EnableLiveLog = true
			config.LiveLogExecutable = abs
			config.EnableTaskclusterProxy = true
			config.TaskclusterProxyExecutable = abs
			config.RunAfterUserCreation = abs
			tc.setup(config)
			err := validateEngineConfig()
			if tc.ok && err != nil {
				t.Fatalf("Expected config to be valid, but got: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("Expected config to be invalid")
			}
		})
	}
}
