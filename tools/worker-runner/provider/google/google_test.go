package google

import (
	"testing"

	ptesting "github.com/taskcluster/taskcluster/v120/tools/workerproto/testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/cfg"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/run"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/tc"
	"github.com/taskcluster/taskcluster/v120/tools/workerproto"
)

func TestGoogleConfigureRun(t *testing.T) {
	runnercfg := &cfg.RunnerConfig{
		Provider: cfg.ProviderConfig{
			ProviderType: "google",
		},
		WorkerImplementation: cfg.WorkerImplementationConfig{
			Implementation: "whatever-worker",
		},
	}

	userData := &UserData{
		WorkerPoolID: "w/p",
		ProviderID:   "gcp1",
		WorkerGroup:  "wg",
		RootURL:      "https://tc.example.com",
	}
	identityPath := "/instance/service-accounts/default/identity?audience=https://tc.example.com&format=full"
	metaData := map[string]string{
		"/instance/id":           "i-123",
		identityPath:             "i-promise",
		"/project/project-id":    "proj-1234",
		"/instance/image":        "img-123",
		"/instance/machine-type": "most-of-the-cloud",
		"/instance/zone":         "/project/1234/zone/in-central1-b",
		"/instance/hostname":     "my-worker.example.com",
		"/instance/network-interfaces/0/access-configs/0/external-ip": "1.2.3.4",
		"/instance/network-interfaces/0/ip":                           "192.168.0.1",
	}
	mds := &fakeMetadataService{nil, userData, metaData}

	p, err := new(runnercfg, tc.FakeWorkerManagerClientFactory, mds)
	require.NoError(t, err, "creating provider")

	state := run.State{}
	err = p.ConfigureRun(&state)
	require.NoError(t, err, "ConfigureRun")

	require.Equal(t, "https://tc.example.com", state.RootURL, "rootURL is correct")
	require.Equal(t, "gcp1", state.ProviderID, "providerID is correct")
	require.Equal(t, "w/p", state.WorkerPoolID, "workerPoolID is correct")
	require.Equal(t, "wg", state.WorkerGroup, "workerGroup is correct")
	require.Equal(t, "i-123", state.WorkerID, "workerID is correct")

	require.Equal(t, map[string]any{
		"project-id":      "proj-1234",
		"image":           "img-123",
		"instance-type":   "most-of-the-cloud",
		"instance-id":     "i-123",
		"zone":            "in-central1-b",
		"region":          "in-central1",
		"public-ipv4":     "1.2.3.4",
		"public-hostname": "my-worker.example.com",
		"local-ipv4":      "192.168.0.1",
	}, state.ProviderMetadata, "providerMetadata is correct")

	require.Equal(t, "google", state.WorkerLocation["cloud"])
	require.Equal(t, "in-central1", state.WorkerLocation["region"])
	require.Equal(t, "in-central1-b", state.WorkerLocation["zone"])

	wkr := ptesting.NewFakeWorkerWithCapabilities()
	defer wkr.Close()

	p.SetProtocol(wkr.RunnerProtocol)
	require.NoError(t, p.WorkerStarted(&state))
	wkr.RunnerProtocol.Start(false)
	wkr.RunnerProtocol.WaitUntilInitialized()

	proof, err := p.GetWorkerIdentityProof()
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"token": "i-promise",
	}, proof)
}

func TestCheckTerminationTime(t *testing.T) {
	test := func(t *testing.T, proto *workerproto.Protocol) {
		t.Helper()

		userData := &UserData{
			WorkerPoolID: "w/p",
			ProviderID:   "gcp1",
			WorkerGroup:  "wg",
			RootURL:      "https://tc.example.com",
		}
		identityPath := "/instance/service-accounts/default/identity?audience=https://tc.example.com&format=full"
		metaData := map[string]string{
			"/instance/id":           "i-123",
			identityPath:             "i-promise",
			"/project/project-id":    "proj-1234",
			"/instance/image":        "img-123",
			"/instance/machine-type": "most-of-the-cloud",
			"/instance/zone":         "/project/1234/zone/in-central1-b",
			"/instance/hostname":     "my-worker.example.com",
			"/instance/network-interfaces/0/access-configs/0/external-ip": "1.2.3.4",
			"/instance/network-interfaces/0/ip":                           "192.168.0.1",
		}
		mds := &fakeMetadataService{nil, userData, metaData}
		p := &GoogleProvider{
			runnercfg:                  nil,
			workerManagerClientFactory: nil,
			metadataService:            mds,
			proto:                      proto,
			terminationMsgSent:         false,
		}

		state := &run.State{}
		proto.AddCapability("graceful-termination")
		proto.Start(false)

		// not time yet..
		require.False(t, p.checkTerminationTime(state))
		require.Equal(t, "", state.TerminationReason)

		metaData["/instance/preempted?wait_for_change=true"] = "TRUE"
		require.True(t, p.checkTerminationTime(state))
		require.Equal(t, run.TerminationReasonPreempted, state.TerminationReason)
	}

	t.Run("without capability", func(t *testing.T) {
		wkr := ptesting.NewFakeWorkerWithCapabilities()
		defer wkr.Close()

		gotTerm := wkr.MessageReceivedFunc("graceful-termination", nil)

		test(t, wkr.RunnerProtocol)

		require.False(t, gotTerm())
	})

	t.Run("with capability", func(t *testing.T) {
		wkr := ptesting.NewFakeWorkerWithCapabilities("graceful-termination")
		defer wkr.Close()

		gotTerm := wkr.MessageReceivedFunc("graceful-termination", nil)

		test(t, wkr.RunnerProtocol)

		require.True(t, gotTerm())
	})
}
