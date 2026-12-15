//go:build multiuser

package main

import (
	"encoding/json"
	"reflect"
	"runtime"
	"testing"

	"github.com/mcuadros/go-defaults"
	"github.com/taskcluster/taskcluster/v119/tools/d2g/dockerworker"
)

func TestD2GWithChainOfTrust(t *testing.T) {
	skipInDockerIfNoDocker(t)
	setup(t)
	payload := dockerworker.DockerWorkerPayload{
		Command: []string{"/bin/bash", "-c", "echo hello"},
		Image:   dockerworker.DockerImageName("denolehov/curl"),
		Features: dockerworker.DockerWorkerFeatureFlags{
			ChainOfTrust: true,
		},
		MaxRunTime: 30,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	switch runtime.GOOS {
	case "linux":
		taskID := submitAndAssert(t, td, payload, "completed", "completed")
		t.Log(LogText(t))
		cotUnsignedBytes := getArtifactContent(t, taskID, "public/chain-of-trust.json")
		var cotCert ChainOfTrustData
		err := json.Unmarshal(cotUnsignedBytes, &cotCert)
		if err != nil {
			t.Fatalf("Could not unmarshal public/chain-of-trust.json into go type ChainOfTrustData: %v", err)
		}
		cotCertTaskPayload := new(dockerworker.DockerWorkerPayload)
		defaults.SetDefaults(cotCertTaskPayload)
		err = json.Unmarshal(cotCert.Task.Payload, &cotCertTaskPayload)
		if err != nil {
			t.Fatalf("Could not unmarshal chain-of-trust.json field task.payload into go type dockerworker.DockerWorkerPayload: %v", err)
		}
		if !reflect.DeepEqual(*cotCertTaskPayload, payload) {
			t.Fatalf("Expected chain of trust cert task payload to match original docker worker payload...\nOriginal:\n%#v\nChain of trust version:\n%#v", payload, cotCertTaskPayload)
		}
		if !reflect.DeepEqual(cotCert.Task.Scopes, td.Scopes) {
			t.Fatalf("Expected chain of trust cert task scopes to match original docker worker scopes...\nOriginal:\n%#v\nChain of trust version:\n%#v", cotCert.Task.Scopes, td.Scopes)
		}
	default:
		_ = submitAndAssert(t, td, payload, "exception", "malformed-payload")
	}
}

func TestD2GAbortedTaskContainerRemoved(t *testing.T) {
	skipInDockerIfNoDocker(t)
	setup(t)
	payload := dockerworker.DockerWorkerPayload{
		Command:    []string{"/bin/bash", "-c", "sleep 300"},
		Image:      dockerworker.DockerImageName("ubuntu:latest"),
		MaxRunTime: 5,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	switch runtime.GOOS {
	case "linux":
		_ = submitAndAssert(t, td, payload, "failed", "failed")
		assertTaskContainerRemoved(t)
	default:
		_ = submitAndAssert(t, td, payload, "exception", "malformed-payload")
	}
}
