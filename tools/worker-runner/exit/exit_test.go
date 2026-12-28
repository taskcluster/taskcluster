package exit

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/taskcluster/httpbackoff/v3"
	taskcluster "github.com/taskcluster/taskcluster/v120/clients/client-go"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/cfg"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/run"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/tc"
	"github.com/taskcluster/taskcluster/v120/tools/workerproto"
	ptesting "github.com/taskcluster/taskcluster/v120/tools/workerproto/testing"
)

func TestShutdownMessage(t *testing.T) {
	wkr := ptesting.NewFakeWorkerWithCapabilities("shutdown")
	defer wkr.Close()

	runnercfg := cfg.RunnerConfig{}
	runnercfg.Provider.ProviderType = "azure"
	state := run.State{
		WorkerPoolID: "w/p",
		WorkerGroup:  "wg",
		WorkerID:     "wid",
	}
	em := new(&runnercfg, &state, tc.FakeWorkerManagerClientFactory)

	em.SetProtocol(wkr.RunnerProtocol)
	wkr.RunnerProtocol.Start(false)
	wkr.RunnerProtocol.WaitUntilInitialized()
	wkr.WorkerProtocol.Start(true)

	wkr.WorkerProtocol.Send(workerproto.Message{
		Type:       "shutdown",
		Properties: map[string]any{},
	})
	wkr.FlushMessagesToRunner()

	removals := tc.FakeWorkerManagerWorkerRemovals()
	require.Equal(t, len(removals), 1)
	removal := removals[0]
	require.Equal(t, removal.WorkerPoolID, state.WorkerPoolID)
	require.Equal(t, removal.WorkerGroup, state.WorkerGroup)
	require.Equal(t, removal.WorkerID, state.WorkerID)
}

func TestShutdownDynamic(t *testing.T) {
	runnercfg := cfg.RunnerConfig{}
	runnercfg.Provider.ProviderType = "azure"
	state := run.State{
		WorkerPoolID: "w/p",
		WorkerGroup:  "wg",
		WorkerID:     "wid",
	}
	em := new(&runnercfg, &state, tc.FakeWorkerManagerClientFactory)

	em.shutdown()

	removals := tc.FakeWorkerManagerWorkerRemovals()
	require.Equal(t, len(removals), 1)
	removal := removals[0]
	require.Equal(t, removal.WorkerPoolID, state.WorkerPoolID)
	require.Equal(t, removal.WorkerGroup, state.WorkerGroup)
	require.Equal(t, removal.WorkerID, state.WorkerID)
	require.Equal(t, "", removal.Reason)
}

func TestShutdownPreempted(t *testing.T) {
	runnercfg := cfg.RunnerConfig{}
	runnercfg.Provider.ProviderType = "google"
	state := run.State{
		WorkerPoolID: "w/p",
		WorkerGroup:  "wg",
		WorkerID:     "wid",
	}
	state.SetTerminationReason(run.TerminationReasonPreempted)
	em := new(&runnercfg, &state, tc.FakeWorkerManagerClientFactory)

	em.shutdown()

	removals := tc.FakeWorkerManagerWorkerRemovals()
	require.Equal(t, len(removals), 1)
	require.Equal(t, run.TerminationReasonPreempted, removals[0].Reason)
}

// rejectingWorkerManager fails removeWorker calls that have a reason with the given status
type rejectingWorkerManager struct {
	tc.WorkerManager
	status int
	calls  []string
}

func (wm *rejectingWorkerManager) RemoveWorker(workerPoolID, workerGroup, workerID, reason string) error {
	wm.calls = append(wm.calls, reason)
	if reason != "" {
		return &taskcluster.APICallException{
			CallSummary: &taskcluster.CallSummary{},
			RootCause:   httpbackoff.BadHttpResponseCode{HttpResponseCode: wm.status},
		}
	}
	return nil
}

func TestShutdownReasonRejected(t *testing.T) {
	runnercfg := cfg.RunnerConfig{}
	runnercfg.Provider.ProviderType = "google"
	state := run.State{TerminationReason: run.TerminationReasonPreempted}
	wm := &rejectingWorkerManager{status: 400}
	em := new(&runnercfg, &state, func(string, *taskcluster.Credentials) (tc.WorkerManager, error) {
		return wm, nil
	})

	em.shutdown()

	require.Equal(t, []string{"preempted", ""}, wm.calls)
}

func TestIsBadRequest(t *testing.T) {
	wm := &rejectingWorkerManager{status: 400}
	require.True(t, isBadRequest(wm.RemoveWorker("w/p", "wg", "wid", "preempted")))
	wm.status = 503
	require.False(t, isBadRequest(wm.RemoveWorker("w/p", "wg", "wid", "preempted")))
	require.False(t, isBadRequest(errors.New("network down")))
	require.False(t, isBadRequest(nil))
}

func TestShutdownStatic(t *testing.T) {
	runnercfg := cfg.RunnerConfig{}
	runnercfg.Provider.ProviderType = "static"
	state := run.State{}
	em := new(&runnercfg, &state, tc.FakeWorkerManagerClientFactory)

	em.shutdown()

	removals := tc.FakeWorkerManagerWorkerRemovals()
	require.Equal(t, len(removals), 0)
}
