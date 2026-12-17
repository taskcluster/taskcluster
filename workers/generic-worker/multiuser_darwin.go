//go:build multiuser

package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/taskcluster/taskcluster/v119/workers/generic-worker/process"
	gwruntime "github.com/taskcluster/taskcluster/v119/workers/generic-worker/runtime"
)

func defaultTasksDir() string {
	return "/Users"
}

func PreRebootSetup(nextTaskUser *gwruntime.OSUser) {

	homeDir := filepath.Join("/Users", nextTaskUser.Name)
	logPath := filepath.Join(homeDir, "gw-launch-agent.log")
	libraryDir := filepath.Join(homeDir, "Library")
	agentDir := filepath.Join(libraryDir, "LaunchAgents")
	plistPath := filepath.Join(agentDir, "com.mozilla.genericworker.launchagent.plist")

	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
  "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.mozilla.genericworker.launchagent</string>
    <key>ProgramArguments</key>
    <array>
        <string>` + gwruntime.GenericWorkerBinary() + `</string>
        <string>launch-agent</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>` + logPath + `</string>
    <key>StandardErrorPath</key>
    <string>` + logPath + `</string>
</dict>
</plist>`

	if err := os.MkdirAll(agentDir, 0755); err != nil {
		panic(err)
	}

	if err := os.WriteFile(plistPath, []byte(plist), 0644); err != nil {
		panic(err)
	}

	for _, path := range []string{
		libraryDir,
		agentDir,
		plistPath,
	} {
		if err := makeFileOrDirReadWritableForUser(false, path, nextTaskUser); err != nil {
			panic(err)
		}
	}
}

// If there are system updates, this could take several minutes, let's be generous here
const launchAgentReadyTimeout = 15 * time.Minute

// waitForTaskUserSession blocks until the task user's launch agent is working
func waitForTaskUserSession(ctx *TaskContext) error {
	pd, err := process.TaskUserPlatformData(ctx.User, config.HeadlessTasks)
	if err != nil {
		return fmt.Errorf("could not build platform data for task user %v: %w", ctx.User.Name, err)
	}
	log.Printf("Waiting (up to %v) for launch agent of task user %v to become ready...", launchAgentReadyTimeout, ctx.User.Name)
	deadline := time.Now().Add(launchAgentReadyTimeout)
	for attempt := 1; ; attempt++ {
		gotUser, probeErr := taskUserName(pd, ctx.TaskDir)
		if probeErr == nil && gotUser == ctx.User.Name {
			log.Printf("Launch agent of task user %v is ready", ctx.User.Name)
			return nil
		}
		if time.Now().After(deadline) {
			if probeErr != nil {
				return fmt.Errorf("launch agent of task user %v did not become ready within %v: %w", ctx.User.Name, launchAgentReadyTimeout, probeErr)
			}
			return fmt.Errorf("launch agent reported user %q, want %q, within %v", gotUser, ctx.User.Name, launchAgentReadyTimeout)
		}
		log.Printf("Launch agent of task user %v not ready yet (attempt %d): user=%q err=%v", ctx.User.Name, attempt, gotUser, probeErr)
		time.Sleep(2 * time.Second)
	}
}

// taskUserName runs `id -un` as the task user via its launch agent and
// returns the username.
func taskUserName(pd *process.PlatformData, taskDir string) (string, error) {
	cmd, err := process.NewCommand([]string{"/usr/bin/id", "-un"}, taskDir, []string{}, pd)
	if err != nil {
		return "", fmt.Errorf("could not create `id -un` command: %w", err)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	result := cmd.Execute()
	if !result.Succeeded() {
		return "", fmt.Errorf("`id -un` could not be run as the task user: %v", result)
	}
	return strings.TrimSpace(out.String()), nil
}

func platformTargets(arguments map[string]any) ExitCode {
	switch {
	case arguments["launch-agent"]:
		err := launchAgent()
		exitOnError(CANT_LAUNCH_AGENT, err, "Cannot launch agent")
	default:
		log.Print("Internal error - no target found to run, yet command line parsing successful")
		return INTERNAL_ERROR
	}
	return 0
}

func platformFeatures() []Feature {
	return []Feature{
		&RunTaskAsCurrentUserFeature{},
		// keep chain of trust as low down as possible, as it checks permissions
		// of signing key file, and a feature could change them, so we want these
		// checks as late as possible
		&ChainOfTrustFeature{},
		// ArtifactFeature last in the list, to match previous behaviour. It
		// may be possible to move further up at some point, but then task
		// log comments might need to be adjusted (since they refer to other
		// features running later in the Stop() method).
		&ArtifactFeature{},
	}
}
