package main

import (
	"encoding/base64"
	"net"
	"os"
	"testing"

	"github.com/mcuadros/go-defaults"
)

func TestTaskclusterProxy(t *testing.T) {
	setup(t)
	testTaskclusterProxy(t, FeatureFlags{TaskclusterProxy: true})
}

// testTaskclusterProxy runs a task with the given features that fetches an
// artifact through taskcluster-proxy, after the worker has refreshed the
// proxy's credentials. Call setup(t) first.
func testTaskclusterProxy(t *testing.T, features FeatureFlags, scopes ...string) {
	t.Helper()

	taskID := CreateArtifactFromFile(t, "SampleArtifacts/_/X.txt", "SampleArtifacts/_/X.txt")

	// We base64 encode the url, because I can't get to the bottom of the
	// windows command escaping issues, so I haven't worked out how to
	// correctly escape the URL in the batch script that is generated from the
	// command. Base64 encoded strings don't require any batch script escaping,
	// so this is a cheap solution to the problem.
	base64EncodedURL := base64.StdEncoding.EncodeToString(
		// note that curlget.go substitutes the literal TASKCLUSTER_PROXY_URL
		// with the actual value of the environment variable in its environment
		[]byte("TASKCLUSTER_PROXY_URL/queue/v1/task/" + taskID + "/artifacts/SampleArtifacts%2F_%2FX.txt"),
	)

	payload := GenericWorkerPayload{
		Command: append(
			append(
				GoEnv(),
				// long enough to reclaim and get new credentials
				sleep(12)...,
			),
			goRun(
				"curlget.go",
				base64EncodedURL,
			)...,
		),
		MaxRunTime: 180,
		Env:        map[string]string{},
		Features:   features,
	}
	defaults.SetDefaults(&payload)

	// need to set _after_ setting defaults, since this is the zero value
	// so setting it before would cause SetDefaults to change it to true
	payload.Features.LiveLog = false

	for _, envVar := range []string{
		"PATH",
		"GOPATH",
		"GOROOT",
	} {
		if v, exists := os.LookupEnv(envVar); exists {
			payload.Env[envVar] = v
		}
	}
	td := testTask(t)
	td.Scopes = append([]string{"queue:get-artifact:SampleArtifacts/_/X.txt"}, scopes...)
	td.Dependencies = []string{taskID}
	reclaimEvery5Seconds = true
	taskID = submitAndAssert(t, td, payload, "completed", "completed")
	reclaimEvery5Seconds = false

	expectedArtifacts := ExpectedArtifacts{
		"public/logs/live_backing.log": {
			Extracts: []string{
				"test artifact",
				"Successfully refreshed taskcluster-proxy credentials",
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
			Expires:         td.Expires,
		},
	}

	expectedArtifacts.Validate(t, taskID, 0)
}

// https://github.com/taskcluster/taskcluster/issues/9713
// A failed credential refresh must not panic: the callback runs on the
// reclaim goroutine, so a panic kills the worker while the task is still
// claimed.
func TestTaskclusterProxyCredentialRefreshFailureDoesNotPanic(t *testing.T) {
	// Find a port with nothing listening on it.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("could not listen: %v", err)
	}
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	if err := l.Close(); err != nil {
		t.Fatalf("could not close listener: %v", err)
	}

	task := &TaskRun{
		TaskID: "task-id",
		Status: claimed,
	}
	task.StatusManager = &TaskStatusManager{
		task:                  task,
		statusChangeListeners: map[*TaskStatusChangeListener]bool{},
	}
	proxyTask := &TaskclusterProxyTask{
		task:                    task,
		taskclusterProxyAddress: "127.0.0.1",
		taskclusterProxyPort:    port,
	}
	proxyTask.registerCredentialRefresh()

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("credential refresh callback panicked: %v", r)
		}
	}()
	proxyTask.taskStatusChangeListener.Callback(reclaimed)
}
