//go:build insecure

package main

// tcProxyAllowedUser returns the OS user that taskcluster-proxy should treat
// as the task.
func tcProxyAllowedUser(task *TaskRun) (string, error) {
	return task.Context.User.Name, nil
}
