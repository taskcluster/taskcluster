//go:build insecure

package main

import (
	"fmt"
	"testing"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
	gwruntime "github.com/taskcluster/taskcluster/v120/workers/generic-worker/runtime"
)

func engineTestSetup(t *testing.T, testConfig *gwconfig.Config) {
	t.Helper()
	runningTests = true
	testConfig.EnableD2G(t)
	testConfig.DockerExecutable = dockerExecutableForTests()
	// Needed for tests that don't call RunWorker()
	// but test methods/functions directly
	taskContext = &TaskContext{
		User:                 &gwruntime.OSUser{},
		TaskDir:              testdataDir,
		ReservedArtifactsDir: testdataDir,
	}
}

func printEnvVar(varName string) [][]string {
	return [][]string{
		{
			"/usr/bin/env",
			"bash",
			"-c",
			fmt.Sprintf("echo %s=$%s", varName, varName),
		},
	}
}

// keysTestDir returns a directory for the key generator tests. The insecure
// engine doesn't check where keys are.
func keysTestDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

// newCommandAsTaskUser creates a command that runs as the task user. On the
// insecure engine that is the current user, so pd is not needed.
func newCommandAsTaskUser(commandLine []string, workingDirectory string, env []string, _ *process.PlatformData) (*process.Command, error) {
	return process.NewCommand(commandLine, workingDirectory, env)
}
