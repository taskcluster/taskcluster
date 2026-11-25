//go:build multiuser

package main

import (
	"os/user"
	"testing"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/gwconfig"
	gwruntime "github.com/taskcluster/taskcluster/v118/workers/generic-worker/runtime"
)

// TestTaskclusterProxyRunTaskAsCurrentUser checks that a task running as the
// worker's own user (root/SYSTEM) still has full proxy access, even though
// taskcluster-proxy otherwise only lets root/SYSTEM refresh credentials.
func TestTaskclusterProxyRunTaskAsCurrentUser(t *testing.T) {
	setup(t)
	testTaskclusterProxy(t,
		FeatureFlags{TaskclusterProxy: true, RunTaskAsCurrentUser: true},
		"generic-worker:run-task-as-current-user:"+config.ProvisionerID+"/"+config.WorkerType,
	)
}

// TestTcProxyAllowedUser checks that the worker's own user only becomes the
// proxy's allowed user when runTaskAsCurrentUser is both requested and
// enabled, since the proxy starts before that feature's own check runs.
func TestTcProxyAllowedUser(t *testing.T) {
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	oldConfig := config
	t.Cleanup(func() { config = oldConfig })

	for _, tc := range []struct {
		name      string
		requested bool
		enabled   bool
		capacity  uint8
		want      string
	}{
		{"requested and enabled", true, true, 1, current.Username},
		{"requested but disabled", true, false, 1, "task_user"},
		{"requested with capacity 2", true, true, 2, "task_user"},
		{"not requested", false, true, 1, "task_user"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config = &gwconfig.Config{}
			config.EnableRunTaskAsCurrentUser = tc.enabled
			config.Capacity = tc.capacity
			task := &TaskRun{
				Payload: GenericWorkerPayload{Features: FeatureFlags{RunTaskAsCurrentUser: tc.requested}},
				Context: &TaskContext{User: &gwruntime.OSUser{Name: "task_user"}},
			}
			got, err := tcProxyAllowedUser(task)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
