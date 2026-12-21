//go:build multiuser

package process

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// HandshakeAckByte is the ACK byte ('K') sent by the agent to the daemon
	// in Phase 2 of the three-phase protocol to signal handshake consumption.
	HandshakeAckByte = 'K'
)

type (
	Command struct {
		// ResourceMonitor is a function that monitors the system's resource usage.
		// It should send the resource usage data to the first channel of type
		// *ResourceUsage and stop measuring usage when the second channel of
		// type struct{} is closed.
		ResourceMonitor func(chan *ResourceUsage, chan struct{})
		mutex           sync.RWMutex
		*exec.Cmd
		// abort channel is closed when Kill() is called so that Execute() can
		// return even if cmd.Wait() is blocked. This is useful since cmd.Wait()
		// sometimes does not return promptly.
		abort     chan struct{}
		abortOnce sync.Once
		// Once command has run, Result is updated (similar to cmd.ProcessState)
		result *Result
		conn   net.Conn
		// keeps files reachable
		auxFiles []*os.File
	}

	CommandRequest struct {
		Path    string   `json:"path"`
		Args    []string `json:"args"`
		Env     []string `json:"env"`
		Dir     string   `json:"dir"`
		Stdin   bool     `json:"stdin"`
		Stdout  bool     `json:"stdout"`
		Stderr  bool     `json:"stderr"`
		Setctty bool     `json:"setctty"`
		Setpgid bool     `json:"setpgid"`
		Setsid  bool     `json:"setsid"`
	}

	// FDHandshake is sent via WriteMsgUnix with file descriptors (SCM_RIGHTS).
	// The agent responds with an ACK byte, then the daemon sends the full CommandRequest.
	FDHandshake struct {
		NumFDs      int `json:"num_fds"`
		PayloadSize int `json:"payload_size"`
	}
)

func connectWithRetry(socketPath string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	interval := 500 * time.Millisecond
	// DO NOT MERGE diagnostics: a shorter ticker interval.
	if os.Getenv("GW_DIAG_TICK50") == "1" {
		interval = 50 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	// DO NOT MERGE diagnostics: wait 500ms with time.Sleep, then connect.
	if os.Getenv("GW_DIAG_SLEEPWAIT") == "1" {
		time.Sleep(500 * time.Millisecond)
		if conn, err := net.Dial("unix", socketPath); err == nil {
			return conn, nil
		}
	}
	// DO NOT MERGE diagnostics: try straight away, as in #9720.
	if os.Getenv("GW_DIAG_CONNECT_NOWAIT") == "1" {
		if conn, err := net.Dial("unix", socketPath); err == nil {
			return conn, nil
		}
	}

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timeout reached waiting for launch agent socket: %w", ctx.Err())
		case <-ticker.C:
			if _, err := os.Stat(socketPath); errors.Is(err, os.ErrNotExist) {
				// Socket file not yet present — skip connection attempt
				continue
			}
			conn, err := net.Dial("unix", socketPath)
			if err == nil {
				return conn, nil // success!
			}
			log.Print(err)
		}
	}
}

func WriteFrame(w io.Writer, payload []byte) error {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
	if _, err := w.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func ReadFrame(r io.Reader) ([]byte, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(lenBuf[:])
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// shouldNotUseAgent returns true if c should not be started via the Generic
// Worker Launch Agent, but instead should be launched as a regular subprocess.
func (c *Command) shouldNotUseAgent() bool {
	return Headless || c.SysProcAttr == nil || c.SysProcAttr.Credential == nil || c.SysProcAttr.Credential.Uid == 0
}

func (c *Command) Start() error {

	// If command is meant to run as current user, or in headless mode (no
	// desktop => no launch agent) don't send it to the launch agent...
	if c.shouldNotUseAgent() {
		return c.Cmd.Start()
	}

	// As exec.Cmd.Start does, fail if the program could not be found.
	if c.Err != nil {
		return c.Err
	}

	request := CommandRequest{
		Path:    c.Path,
		Args:    c.Args,
		Env:     c.Env,
		Dir:     c.Dir,
		Setctty: c.SysProcAttr.Setctty,
		Setpgid: c.SysProcAttr.Setpgid,
		Setsid:  c.SysProcAttr.Setsid,
	}

	socketPath := "/tmp/launch-agent.sock"

	// Connect to the Launch Agent's Unix Domain Socket
	connectStart := time.Now()
	conn, err := connectWithRetry(socketPath, time.Minute)
	if err != nil {
		return fmt.Errorf("error connecting to launch agent: %w", err)
	}
	c.conn = conn
	log.Printf("Connected to launch agent after %s", secs(time.Since(connectStart)))

	fds := []int{}
	gofuncs := []func(){}

	// declare outside of if statements so that file descriptors don't get garbage collected
	var stdinReader, stdinWriter, stdoutReader, stdoutWriter, stderrReader, stderrWriter *os.File
	var errPipe error

	if c.Stdin != nil {
		request.Stdin = true
		stdinReader, stdinWriter, errPipe = os.Pipe()
		if errPipe != nil {
			return fmt.Errorf("failed to create stdin pipe: %w", errPipe)
		}
		gofuncs = append(gofuncs, func() {
			_, _ = io.Copy(stdinWriter, c.Stdin)
			stdinWriter.Close()
		})
		fds = append(fds, int(stdinReader.Fd()))
		// not sure if this is needed, but let's make sure both ends of the
		// pipe are not garbage collected until we've finished using them!
		c.auxFiles = append(c.auxFiles, stdinReader)
	}

	if c.Stdout != nil {
		request.Stdout = true
		stdoutReader, stdoutWriter, errPipe = os.Pipe()
		if errPipe != nil {
			return fmt.Errorf("failed to create stdout pipe: %w", errPipe)
		}
		gofuncs = append(gofuncs, func() {
			_, _ = io.Copy(c.Stdout, stdoutReader)
			stdoutReader.Close()
		})
		fds = append(fds, int(stdoutWriter.Fd()))
		// not sure if this is needed, but let's make sure both ends of the
		// pipe are not garbage collected until we've finished using them!
		c.auxFiles = append(c.auxFiles, stdoutWriter)
	}

	if c.Stderr != nil {
		request.Stderr = true
		stderrReader, stderrWriter, errPipe = os.Pipe()
		if errPipe != nil {
			return fmt.Errorf("failed to create stderr pipe: %w", errPipe)
		}
		gofuncs = append(gofuncs, func() {
			_, _ = io.Copy(c.Stderr, stderrReader)
			stderrReader.Close()
		})
		fds = append(fds, int(stderrWriter.Fd()))
		// not sure if this is needed, but let's make sure both ends of the
		// pipe are not garbage collected until we've finished using them!
		c.auxFiles = append(c.auxFiles, stderrWriter)
	}

	log.Printf("FDs: %#v", fds)

	// Marshal the full command request
	payload, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	log.Printf("Request to be sent from daemon (%d bytes): %v", len(payload), string(payload))

	// Three-phase protocol with ACK synchronization:
	// Phase 1: Send file descriptors + handshake via WriteMsgUnix (SCM_RIGHTS)
	// Phase 2: Wait for agent ACK (ensures agent has consumed the handshake)
	// Phase 3: Send full command request via WriteFrame (no size limit)

	handshake := FDHandshake{
		NumFDs:      len(fds),
		PayloadSize: len(payload),
	}

	handshakeJSON, err := json.Marshal(handshake)
	if err != nil {
		return fmt.Errorf("failed to marshal handshake: %w", err)
	}

	// Phase 1: Send FDs and handshake
	rights := unix.UnixRights(fds...)
	handshakeStart := time.Now()
	_, _, err = conn.(*net.UnixConn).WriteMsgUnix(handshakeJSON, rights, nil)
	if err != nil {
		return fmt.Errorf("failed to write handshake to unix socket: %w", err)
	}
	handshakeSent := time.Now()
	// TEMPORARY DIAGNOSTICS: trace the agent if the ACK is late (see agenttrace_darwin.go)
	trace := startAgentTrace(conn.(*net.UnixConn), handshakeSent)

	log.Printf("Sent handshake: %d FDs, %d byte payload (write took %s)", len(fds), len(payload), secs(handshakeSent.Sub(handshakeStart)))

	// Phase 2: Wait for ACK from agent (single byte confirming handshake received)
	ackBuf := make([]byte, 1)
	_, err = io.ReadFull(conn, ackBuf)
	ackAt := time.Now()
	trace.ack(ackAt, err)
	if err != nil {
		return fmt.Errorf("failed to read handshake ACK: %w", err)
	}
	if ackBuf[0] != HandshakeAckByte {
		return fmt.Errorf("invalid ACK byte: expected %#x, got %#x", HandshakeAckByte, ackBuf[0])
	}

	log.Printf("Received ACK after %s, sending payload", secs(ackAt.Sub(handshakeSent)))

	// Phase 3: Send full command request using framed protocol
	err = WriteFrame(conn, payload)
	if err != nil {
		return fmt.Errorf("failed to write command request frame: %w", err)
	}

	// Only start io/copy go routines after writing FDs to the socket, to avoid
	// prematurely consuming/publishing data
	for _, f := range gofuncs {
		go f()
	}

	log.Print("Request sent, reading response")

	// Read response

	frame, err := ReadFrame(c.conn)
	if err != nil {
		return fmt.Errorf("read failed: %w", err)
	}
	responseAt := time.Now()
	var resp Result
	if err := json.Unmarshal(frame, &resp); err != nil {
		return fmt.Errorf("bad JSON: %w", err)
	}
	log.Printf("Response after %s since ACK (%s since connect): %#v", secs(responseAt.Sub(ackAt)), secs(responseAt.Sub(connectStart)), resp)
	// update value, not pointer, since other code may be holding onto pointer value
	*c.result = resp
	return c.result.SystemError
}

func (c *Command) Wait() error {
	// If not using Generic Worker launch agent, use the standard library Wait method instead
	if c.shouldNotUseAgent() {
		return c.Cmd.Wait()
	}
	defer func() {
		c.auxFiles = nil
	}()
	defer c.conn.Close()
	c.mutex.RLock()
	systemError, pid := c.result.SystemError, c.result.Pid
	c.mutex.RUnlock()
	if systemError != nil {
		return systemError
	}
	if pid == 0 {
		return errors.New("wait called but PID not set")
	}
	resultReceived := false
	for {
		frame, err := ReadFrame(c.conn)
		if err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("read failed: %w", err)
		}
		var resp Result
		if err := json.Unmarshal(frame, &resp); err != nil {
			return fmt.Errorf("bad JSON: %w", err)
		}
		log.Printf("Daemon: result received: %#v", resp)
		c.mutex.Lock()
		// Don't clobber the result if the task was already resolved through abortion
		if !c.result.Aborted {
			// update value, not pointer, since other code may be holding onto pointer value
			*c.result = resp
		}
		c.mutex.Unlock()
		resultReceived = true
	}
	if !resultReceived {
		return errors.New("no result received")
	}
	return nil
}
