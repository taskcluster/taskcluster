package main

import (
	"testing"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
)

func TestTaskclusterProxyDockerBridgeWithoutDockerExecutable(t *testing.T) {
	oldConfig := config
	t.Cleanup(func() { config = oldConfig })
	config = &gwconfig.Config{}
	task := &TaskRun{}
	task.Payload.TaskclusterProxyInterface = "docker-bridge"
	l := &TaskclusterProxyTask{task: task}
	err := l.Start()
	if err == nil {
		t.Fatal("Expected docker-bridge to fail without dockerExecutable")
	}
	if err.Reason != malformedPayload {
		t.Fatalf("Expected malformed-payload, but got %v: %v", err.Reason, err)
	}
}
