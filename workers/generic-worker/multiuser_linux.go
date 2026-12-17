//go:build multiuser

package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/taskcluster/taskcluster/v119/workers/generic-worker/process"
	gwruntime "github.com/taskcluster/taskcluster/v119/workers/generic-worker/runtime"
)

func defaultTasksDir() string {
	return "/home"
}

func platformFeatures() []Feature {
	return []Feature{
		&RunTaskAsCurrentUserFeature{},
		&LoopbackAudioFeature{},
		&LoopbackVideoFeature{},
		// keep chain of trust as low down as possible, as it checks permissions
		// of signing key file, and a feature could change them, so we want these
		// checks as late as possible
		&ChainOfTrustFeature{},
		// ArtifactFeature second-to-last in the list, to match previous behaviour.
		// It may be possible to move further up at some point, but then task
		// log comments might need to be adjusted (since they refer to other
		// features running later in the Stop() method).
		&ArtifactFeature{},
		// D2GFeature last in the list so that ArtifactFeature can upload
		// any artifacts copied out of the container.
		&D2GFeature{},
	}
}

func PreRebootSetup(nextTaskUser *gwruntime.OSUser) {
}

func waitForTaskUserSession(ctx *TaskContext) error {
	if os.Getenv("GW_SESSION_AGENT") != "1" {
		return gwruntime.WaitForLoginCompletion(5*time.Minute, ctx.User.Name)
	}
	pd, err := process.TaskUserPlatformData(ctx.User, false)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		cmd, err := process.NewCommand([]string{"/usr/bin/id", "-un"}, ctx.TaskDir, []string{}, pd)
		if err == nil {
			var out bytes.Buffer
			cmd.Stdout = &out
			if cmd.Execute().Succeeded() && strings.TrimSpace(out.String()) == ctx.User.Name {
				return nil
			}
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("session agent for %s not ready", ctx.User.Name)
}

func platformTargets(arguments map[string]any) ExitCode {
	if arguments["launch-agent"] == true {
		if err := launchAgent(); err != nil {
			log.Printf("Cannot launch session agent: %v", err)
			return 83
		}
		return 0
	}
	log.Print("Internal error - no target found to run, yet command line parsing successful")
	return INTERNAL_ERROR
}
