package main

import "github.com/taskcluster/taskcluster/v118/internal/scopes"

type (
	Feature interface {
		Initialise() error
		IsEnabled() bool
		IsRequested(task *TaskRun) bool
		NewTaskFeature(task *TaskRun) TaskFeature
		Name() string
	}

	// DisabledReasonProvider is an optional interface that Features can
	// implement to explain why they are disabled (e.g. incompatible with
	// the current capacity setting). When a requested feature is not
	// enabled, the error handler checks for this interface.
	DisabledReasonProvider interface {
		DisabledReason() string
	}

	// DiskSpaceReclaimer is an optional interface for Features that hold
	// resources on the worker, outlasting tasks, that can be deleted to free
	// disk space. Before claiming tasks, the worker calls RemoveUnusedContent
	// on every enabled Feature that implements it, then ReclaimDiskSpace on
	// each of them until there is enough free disk space. Both are called in
	// the order task features are stopped (the reverse of the features list).
	DiskSpaceReclaimer interface {
		// RemoveUnusedContent deletes content that is of no use, such as
		// content left behind by a crash.
		RemoveUnusedContent()
		// ReclaimDiskSpace deletes content that is still of use, if there is
		// not enough free disk space. tasksRunning reports whether any tasks
		// are running.
		ReclaimDiskSpace(tasksRunning bool) error
	}

	TaskFeature interface {
		RequiredScopes() scopes.Required
		ReservedArtifacts() []string
		Start() *CommandExecutionError
		Stop(err *ExecutionErrors)
	}
)
