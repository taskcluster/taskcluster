//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
	gwruntime "github.com/taskcluster/taskcluster/v120/workers/generic-worker/runtime"
)

// lookUpProgramTimeout is how long lookUpProgramAsTaskUser waits for the
// lookup to complete.
var lookUpProgramTimeout = time.Minute

// lookUpProgramStarted is called with the lookup process once it has
// started. Tests replace it.
var lookUpProgramStarted = func(*os.Process) {}

// resolveCommandProgram looks up the program of the task command with the
// given index in the task's PATH, as the task user. Tasks converted from
// Docker Worker payloads are skipped: their command runs docker, which the
// worker generates rather than the task, and resolving it like this keeps
// it the same docker that the worker uses to prepare the image.
func (task *TaskRun) resolveCommandProgram(index int) {
	if task.D2GInfo != nil {
		return
	}
	resolveProgramAsTaskUser(task.Commands[index].Cmd, task.pd, task.Commands[index].Aborted())
}

// resolveProgramAsTaskUser sets c.Path and c.Err the way exec.Command does
// for a program named without a '/', but using the PATH in c.Env rather
// than the worker's, and looking the program up as the task user. Programs
// named with a '/' are left unchanged. The condition and the handling of
// the result follow exec.Command in
// https://github.com/golang/go/blob/go1.27.5/src/os/exec/exec.go; the
// lookup itself is the standard exec.LookPath, run by lookPath (see
// lookpath.go) in the `generic-worker lookpath` subcommand.
//
// If abort is closed before the lookup completes, the lookup is stopped and
// c.Err reports that it was aborted.
func resolveProgramAsTaskUser(c *exec.Cmd, pd *process.PlatformData, abort <-chan struct{}) {
	name := c.Args[0]
	if filepath.Base(name) != name {
		return
	}
	// DO NOT MERGE diagnostics: look the program up as root, as before the
	// lookup as the task user was added.
	if os.Getenv("GW_DIAG_NO_LOOKUP") == "1" {
		lp, err := exec.LookPath(name)
		if lp != "" {
			c.Path = lp
		}
		c.Err = err
		return
	}
	lp, err := lookUpProgramAsTaskUser(name, c.Env, c.Dir, pd, abort)
	if lp != "" {
		c.Path = lp
	} else {
		c.Path = name
	}
	c.Err = err
}

// lookUpProgramAsTaskUser runs `generic-worker lookpath` as the task user,
// with only the PATH from env in its environment, to look up the program
// with the given name. It returns the same path and error as exec.LookPath
// would for that user and PATH. The lookup is killed if abort is closed (a
// nil abort is never closed) or if it doesn't complete within
// lookUpProgramTimeout.
func lookUpProgramAsTaskUser(name string, env []string, dir string, pd *process.PlatformData, abort <-chan struct{}) (string, error) {
	select {
	case <-abort:
		return "", fmt.Errorf("could not look up program %q as task user: aborted", name)
	default:
	}
	if env == nil {
		env = os.Environ()
	}
	lookupEnv := []string{}
	// As for exec.Cmd, the last PATH entry in env wins.
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			lookupEnv = []string{e}
		}
	}
	cmd, err := process.NewCommandNoOutputStreams([]string{gwruntime.GenericWorkerBinary(), "lookpath"}, dir, lookupEnv, pd)
	if err != nil {
		return "", fmt.Errorf("could not look up program %q as task user: %w", name, err)
	}
	var stdout, stderr bytes.Buffer
	// Use the exec.Cmd methods directly, so that on macOS the lookup is not
	// sent to the launch agent.
	c := cmd.Cmd
	c.Stdin = strings.NewReader(name)
	c.Stdout = &stdout
	c.Stderr = &stderr
	c.WaitDelay = 5 * time.Second
	if err := c.Start(); err != nil {
		return "", fmt.Errorf("could not look up program %q as task user: %w", name, err)
	}
	lookUpProgramStarted(c.Process)
	var waitErr error
	done := make(chan struct{})
	go func() {
		waitErr = c.Wait()
		close(done)
	}()
	// Other task processes run as the same user, and could stop the lookup.
	timer := time.NewTimer(lookUpProgramTimeout)
	defer timer.Stop()
	select {
	case <-done:
		err = waitErr
	case <-timer.C:
		_ = c.Process.Kill()
		<-done
		return "", fmt.Errorf("could not look up program %q as task user: timed out after %v", name, lookUpProgramTimeout)
	case <-abort:
		_ = c.Process.Kill()
		<-done
		return "", fmt.Errorf("could not look up program %q as task user: aborted", name)
	}
	if err != nil {
		return "", fmt.Errorf("could not look up program %q as task user: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	var result lookPathResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return "", fmt.Errorf("could not look up program %q as task user: invalid output %q: %w", name, stdout.String(), err)
	}
	lp := string(result.Path)
	switch result.Error {
	case "":
		return lp, nil
	case "not-found":
		return lp, &exec.Error{Name: name, Err: exec.ErrNotFound}
	case "dot":
		return lp, &exec.Error{Name: name, Err: exec.ErrDot}
	default:
		return lp, errors.New(result.Error)
	}
}
