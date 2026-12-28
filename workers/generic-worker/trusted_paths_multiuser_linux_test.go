//go:build multiuser

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
)

func TestValidateEngineConfigDockerExecutable(t *testing.T) {
	abs, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		setup func(*gwconfig.Config)
		ok    bool
	}{
		{"absolute path", func(c *gwconfig.Config) {}, true},
		{"missing", func(c *gwconfig.Config) { c.DockerExecutable = "" }, false},
		{"bare name", func(c *gwconfig.Config) { c.DockerExecutable = "docker" }, false},
		{"relative", func(c *gwconfig.Config) { c.DockerExecutable = filepath.Join("bin", "docker") }, false},
		{"missing but d2g disabled", func(c *gwconfig.Config) { c.DockerExecutable = ""; c.D2GConfig.EnableD2G = false }, true},
		{"bare name with d2g disabled", func(c *gwconfig.Config) { c.DockerExecutable = "docker"; c.D2GConfig.EnableD2G = false }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config = &gwconfig.Config{}
			config.Capacity = 1
			config.D2GConfig.EnableD2G = true
			config.DockerExecutable = abs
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

func TestTrustedPathsDockerExecutableChecked(t *testing.T) {
	wt := newWorkerTree(t)
	docker := filepath.Join(wt.root, "bin", "docker")
	if err := writePrivateFile(docker, []byte("x"), false); err != nil {
		t.Fatal(err)
	}
	wt.config.D2GConfig.EnableD2G = true
	wt.config.DockerExecutable = docker
	if err := wt.check(); err != nil {
		t.Fatalf("Expected a protected docker executable to pass, but got: %v", err)
	}
	makeWritableByOthers(t, docker)
	wantUntrusted(t, wt.check(), docker)
	// Still checked when set with d2g disabled, since taskcluster-proxy's
	// docker-bridge interface also runs it.
	wt.config.D2GConfig.EnableD2G = false
	wantUntrusted(t, wt.check(), docker)
	// Not checked when d2g is disabled and it isn't set.
	wt.config.DockerExecutable = ""
	if err := wt.check(); err != nil {
		t.Fatalf("Expected docker executable not to be checked when unset with d2g disabled, but got: %v", err)
	}
}
