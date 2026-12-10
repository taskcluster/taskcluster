//go:build insecure

package main

import (
	"fmt"
	"testing"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/gwconfig"
	gwruntime "github.com/taskcluster/taskcluster/v118/workers/generic-worker/runtime"
)

func engineTestSetup(t *testing.T, testConfig *gwconfig.Config) {
	t.Helper()
	runningTests = true
	testConfig.EnableD2G(t)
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
