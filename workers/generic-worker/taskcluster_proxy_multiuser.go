//go:build multiuser

package main

import "os/user"

// tcProxyAllowedUser returns the OS user that taskcluster-proxy should treat
// as the task.
func tcProxyAllowedUser(task *TaskRun) (string, error) {
	// With runTaskAsCurrentUser, task commands run as the worker's own user
	// (root/SYSTEM), which taskcluster-proxy otherwise only lets refresh
	// credentials. That feature requires capacity 1, so no other task can
	// reach this proxy. Check it is enabled here, since this feature starts
	// before that feature's own check would fail the task.
	if task.Payload.Features.RunTaskAsCurrentUser && (&RunTaskAsCurrentUserFeature{}).IsEnabled() {
		u, err := user.Current()
		if err != nil {
			return "", err
		}
		return u.Username, nil
	}
	return task.Context.User.Name, nil
}
