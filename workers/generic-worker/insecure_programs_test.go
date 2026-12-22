//go:build insecure

package main

import (
	"path/filepath"
	"testing"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
)

func TestValidateEngineConfigFindsPrograms(t *testing.T) {
	oldConfig := config
	t.Cleanup(func() { config = oldConfig })
	config = &gwconfig.Config{}
	config.Capacity = 1
	config.EnableLiveLog = true
	config.LiveLogExecutable = "sh"
	config.EnableTaskclusterProxy = false
	config.TaskclusterProxyExecutable = "taskcluster-proxy"
	if err := validateEngineConfig(); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(config.LiveLogExecutable) || filepath.Base(config.LiveLogExecutable) != "sh" {
		t.Fatalf("Expected livelogExecutable to be found in PATH, but got %q", config.LiveLogExecutable)
	}
	if config.TaskclusterProxyExecutable != "taskcluster-proxy" {
		t.Fatalf("Expected taskclusterProxyExecutable to be left alone when disabled, but got %q", config.TaskclusterProxyExecutable)
	}
}

func TestValidateEngineConfigFindsDocker(t *testing.T) {
	oldConfig := config
	t.Cleanup(func() { config = oldConfig })
	config = &gwconfig.Config{}
	config.Capacity = 1
	config.DockerExecutable = "sh"
	if err := validateEngineConfig(); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(config.DockerExecutable) || filepath.Base(config.DockerExecutable) != "sh" {
		t.Fatalf("Expected dockerExecutable to be found in PATH, but got %q", config.DockerExecutable)
	}
	config.DockerExecutable = "no-such-program-2103289"
	if err := validateEngineConfig(); err != nil {
		t.Fatal(err)
	}
	if config.DockerExecutable != "" {
		t.Fatalf("Expected dockerExecutable to be cleared when not found, but got %q", config.DockerExecutable)
	}
}

func TestValidateEngineConfigClearsMissingAbsoluteDocker(t *testing.T) {
	oldConfig := config
	t.Cleanup(func() { config = oldConfig })
	config = &gwconfig.Config{}
	config.Capacity = 1
	config.DockerExecutable = filepath.Join(t.TempDir(), "docker")
	if err := validateEngineConfig(); err != nil {
		t.Fatal(err)
	}
	if config.DockerExecutable != "" {
		t.Fatalf("Expected a missing dockerExecutable to be cleared, but got %q", config.DockerExecutable)
	}
}
