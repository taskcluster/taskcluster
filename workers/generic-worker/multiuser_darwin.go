//go:build multiuser

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/taskcluster/taskcluster/v121/workers/generic-worker/process"
	gwruntime "github.com/taskcluster/taskcluster/v121/workers/generic-worker/runtime"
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

func launchAgent() error {

	socketPath := "/tmp/launch-agent.sock"
	// Clean up any existing socket file
	os.Remove(socketPath)

	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("Error creating socket: %w", err)
	}
	defer listener.Close()

	// Restrict access to the socket
	if err := os.Chmod(socketPath, 0600); err != nil {
		return fmt.Errorf("Error setting permissions on socket: %w", err)
	}

	log.Print("Launch Agent listening on", socketPath)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Print("Error accepting connection:", err)
			continue
		}

		go handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	log.Print("Handling connection")
	defer conn.Close()

	var oobn int
	var err error
	var fds []int
	var n int
	var flags int

	// Three-phase protocol with ACK synchronization:
	// Phase 1: Receive file descriptors + handshake via ReadMsgUnix (SCM_RIGHTS)
	// Phase 2: Send ACK byte to daemon (prevents payload from being buffered with handshake)
	// Phase 3: Receive full command request via ReadFrame (no size limit)

	// Phase 1: Receive FDs and handshake
	oob := make([]byte, 1024)
	handshakeBuf := make([]byte, 256)

	n, oobn, flags, _, err = conn.(*net.UnixConn).ReadMsgUnix(handshakeBuf, oob)

	r := &process.Result{}

	// defer function to return response, so even if we exit early due to an error, a response is sent
	defer func() {
		if err != nil {
			if exiterr, ok := err.(*exec.ExitError); ok {
				r.ExitError = exiterr
				log.Printf("Command failed with exit code: %v", err)
			} else {
				r.SystemError = err
				log.Printf("Command encountered system error: %v", err)
			}
		}
		r.SetExitCode()
		msg, _ := json.Marshal(*r)
		_ = process.WriteFrame(conn, msg)
	}()

	if err != nil {
		return
	}

	if flags&unix.MSG_CTRUNC != 0 {
		err = errors.New("generic worker bug: file handles too big for buffer")
		return
	}

	handshakeMsg := handshakeBuf[:n]
	log.Printf("Received handshake: %v", string(handshakeMsg))

	var handshake process.FDHandshake
	err = json.Unmarshal(handshakeMsg, &handshake)
	if err != nil {
		return
	}

	log.Printf("Handshake: expecting %d FDs and %d byte payload", handshake.NumFDs, handshake.PayloadSize)

	fds, err = process.ParseFDs(oob[:oobn])
	// close the received file descriptors if we return before using them
	fdsUsed := false
	defer func() {
		if !fdsUsed {
			for _, fd := range fds {
				_ = unix.Close(fd)
			}
		}
	}()
	if err != nil {
		return
	}
	log.Printf("Received FDs: %#v", fds)

	if len(fds) != handshake.NumFDs {
		err = fmt.Errorf("handshake mismatch: expected %d FDs, got %d", handshake.NumFDs, len(fds))
		return
	}

	// Phase 2: Send ACK to daemon to signal we've consumed the handshake
	// This prevents the daemon from sending the payload before we've read the handshake,
	// which would cause both messages to be buffered together in the socket
	_, err = conn.Write([]byte{process.HandshakeAckByte})
	if err != nil {
		err = fmt.Errorf("failed to send handshake ACK: %w", err)
		return
	}

	log.Print("Sent ACK, waiting for payload")

	// Phase 3: Receive full command request via ReadFrame
	payloadBytes, err := process.ReadFrame(conn)
	if err != nil {
		err = fmt.Errorf("failed to read command request frame: %w", err)
		return
	}

	log.Printf("Received command request payload: %d bytes", len(payloadBytes))

	if len(payloadBytes) != handshake.PayloadSize {
		err = fmt.Errorf("payload size mismatch: expected %d bytes, got %d", handshake.PayloadSize, len(payloadBytes))
		return
	}

	var request process.CommandRequest
	err = json.Unmarshal(payloadBytes, &request)
	if err != nil {
		return
	}

	log.Print("Post-unmarshal")

	err = request.Validate(len(fds))
	if err != nil {
		return
	}

	cmd := exec.Command(request.Path, request.Args[1:]...)
	cmd.Dir = request.Dir
	cmd.Env = request.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: request.Setpgid,
		Setctty: request.Setctty,
		Setsid:  request.Setsid,
	}

	fdsUsed = true
	fdIndex := 0
	if request.Stdin {
		stdin := os.NewFile(uintptr(fds[fdIndex]), "stdin")
		cmd.Stdin = stdin
		fdIndex++
	}
	if request.Stdout {
		stdout := os.NewFile(uintptr(fds[fdIndex]), "stdout")
		cmd.Stdout = stdout
		fdIndex++
	}
	if request.Stderr {
		stderr := os.NewFile(uintptr(fds[fdIndex]), "stderr")
		cmd.Stderr = stderr
		fdIndex++
	}
	log.Printf("Created %d file descriptors", fdIndex)

	started := time.Now()
	// defer function to return response, so even if we exit early due to an error, a response is sent
	defer func() {
		finished := time.Now()
		// Round(0) forces wall time calculation instead of monotonic time in case machine slept etc
		r.Duration = finished.Round(0).Sub(started)
	}()
	err = cmd.Start()
	if err != nil {
		log.Print("Error starting command")
		return
	}

	r.Pid = cmd.Process.Pid
	pidMsg, _ := json.Marshal(*r)
	_ = process.WriteFrame(conn, pidMsg)

	log.Printf("Started command: %s with PID %d\n", request.Path, cmd.Process.Pid)

	exitErr := make(chan error)
	// wait for command to complete in separate go routine, so that later we
	// can handle abortion in parallel to command termination (currently not
	// implemented)
	go func() {
		waitErr := cmd.Wait()
		exitErr <- waitErr
	}()

	err = <-exitErr
	r.UserTime = cmd.ProcessState.UserTime()
	r.KernelTime = cmd.ProcessState.SystemTime()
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
