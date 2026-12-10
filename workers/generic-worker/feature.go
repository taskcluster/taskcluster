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
	// disk space. Before claiming tasks, the worker calls ReclaimDiskSpace on
	// each enabled Feature that implements it, in the order task features are
	// stopped (the reverse of the features list), until there is enough free
	// space. tasksRunning reports whether any tasks are running.
	DiskSpaceReclaimer interface {
		ReclaimDiskSpace(tasksRunning bool) error
	}

	TaskFeature interface {
		RequiredScopes() scopes.Required
		ReservedArtifacts() []string
		Start() *CommandExecutionError
		Stop(err *ExecutionErrors)
	}
)
