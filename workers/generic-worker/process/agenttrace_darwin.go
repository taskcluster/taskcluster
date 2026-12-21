//go:build multiuser

package process

// TEMPORARY DIAGNOSTICS - DO NOT MERGE.
//
// About 2% of launch agent round trips on macOS CI stall for ~1s between the
// client writing its handshake and receiving the agent's ACK. To find out
// what the agent is doing during a stall, Command.Start arms a timer when it
// writes the handshake. If the ACK hasn't arrived after agentTraceThreshold
// (default 300ms, override with env GW_AGENT_TRACE_THRESHOLD, a Go duration),
// it runs a root-owned hook script asynchronously, without blocking or
// slowing the protocol:
//
//	/var/root/gw-trace-script <agent-pid> <stall-start-RFC3339Nano> <output-file>
//
// The output file is /var/root/gw-traces/<UTC time>-pid<agent-pid>.txt,
// created (mode 0600) by the client before the hook starts. The hook runs in
// its own process group, is killed after 60s, and its stdout/stderr are
// appended to the output file. When the ACK arrives, the client appends
// "ack_after=... ack_at=..." to the file, without waiting for the hook.
//
// The hook runs as root, so it is only run if (see traceHookAllowed):
//   - the script is a regular file (not a symlink) owned by root and not
//     group- or world-writable;
//   - its directory is owned by root and not group- or world-writable;
//   - the output directory is a directory (not a symlink) owned by root, not
//     group- or world-writable, and contains fewer than 5 entries.
//
// Otherwise nothing happens, silently.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	agentTraceMaxFiles    = 5
	agentTraceHookTimeout = 60 * time.Second
)

// Variables only so that tests can point them at temp dirs.
var (
	agentTraceScript          = "/var/root/gw-trace-script"
	agentTraceOutDir          = "/var/root/gw-traces"
	agentTraceOwnerUID uint32 = 0
)

var agentTraceThreshold = sync.OnceValue(func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("GW_AGENT_TRACE_THRESHOLD")); err == nil && d > 0 {
		return d
	}
	return 300 * time.Millisecond
})

// secs formats d as seconds with microsecond precision.
func secs(d time.Duration) string {
	return fmt.Sprintf("%.6fs", d.Seconds())
}

// traceHookAllowed returns nil if the hook script may be run as root and its
// output written to outDir, given that both should be owned by ownerUID.
func traceHookAllowed(script, outDir string, ownerUID uint32, maxFiles int) error {
	check := func(path string, wantDir bool) error {
		fi, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if wantDir && !fi.IsDir() {
			return fmt.Errorf("%s: not a directory", path)
		}
		if !wantDir && !fi.Mode().IsRegular() {
			return fmt.Errorf("%s: not a regular file", path)
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("%s: no stat info", path)
		}
		if st.Uid != ownerUID {
			return fmt.Errorf("%s: owned by uid %d, not %d", path, st.Uid, ownerUID)
		}
		if fi.Mode().Perm()&0o022 != 0 {
			return fmt.Errorf("%s: group- or world-writable (%v)", path, fi.Mode().Perm())
		}
		return nil
	}
	if err := check(script, false); err != nil {
		return err
	}
	if err := check(filepath.Dir(script), true); err != nil {
		return err
	}
	if err := check(outDir, true); err != nil {
		return err
	}
	d, err := os.Open(outDir)
	if err != nil {
		return err
	}
	defer d.Close()
	names, err := d.Readdirnames(maxFiles)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if len(names) >= maxFiles {
		return fmt.Errorf("%s: already has %d or more entries", outDir, maxFiles)
	}
	return nil
}

// agentTrace tracks one handshake->ACK wait.
type agentTrace struct {
	conn       *net.UnixConn
	stallStart time.Time
	timer      *time.Timer

	mu      sync.Mutex
	acked   bool
	ackLine string
	outFile string
}

// startAgentTrace arms the stall timer. Call it right after the handshake is
// written; call ack once the ACK read returns (successfully or not).
func startAgentTrace(conn *net.UnixConn, stallStart time.Time) *agentTrace {
	t := &agentTrace{conn: conn, stallStart: stallStart}
	t.timer = time.AfterFunc(agentTraceThreshold(), t.fire)
	return t
}

// ack records the end of the wait. It never blocks: if the timer already
// fired, the trace file is updated in a goroutine.
func (t *agentTrace) ack(ackAt time.Time, ackErr error) {
	if t.timer.Stop() {
		return
	}
	go func() {
		line := fmt.Sprintf("ack_after=%s ack_at=%s", secs(ackAt.Sub(t.stallStart)), ackAt.UTC().Format(time.RFC3339Nano))
		if ackErr != nil {
			line += fmt.Sprintf(" ack_error=%q", ackErr.Error())
		}
		t.mu.Lock()
		t.acked = true
		t.ackLine = line
		out := t.outFile
		t.mu.Unlock()
		if out != "" {
			appendLine(out, line)
		}
	}()
}

func appendLine(path, line string) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\n")
}

func (t *agentTrace) peerPID() int {
	pid := 0
	rc, err := t.conn.SyscallConn()
	if err != nil {
		return 0
	}
	_ = rc.Control(func(fd uintptr) {
		if p, err := unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID); err == nil {
			pid = p
		}
	})
	return pid
}

// fire runs on the timer goroutine when the ACK is late.
func (t *agentTrace) fire() {
	pid := t.peerPID()
	firedAt := time.Now()
	log.Printf("Launch agent ACK not received after %s (agent pid %d)", secs(firedAt.Sub(t.stallStart)), pid)
	if pid <= 0 {
		return
	}
	if traceHookAllowed(agentTraceScript, agentTraceOutDir, agentTraceOwnerUID, agentTraceMaxFiles) != nil {
		return
	}
	name := fmt.Sprintf("%s-pid%d.txt", firedAt.UTC().Format("20060102T150405.000Z"), pid)
	out := filepath.Join(agentTraceOutDir, name)
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	stall := t.stallStart.UTC().Format(time.RFC3339Nano)
	_, _ = fmt.Fprintf(f, "gw agent trace: stall_start=%s fired_at=%s agent_pid=%d client_pid=%d\n",
		stall, firedAt.UTC().Format(time.RFC3339Nano), pid, os.Getpid())

	ctx, cancel := context.WithTimeout(context.Background(), agentTraceHookTimeout)
	cmd := exec.CommandContext(ctx, agentTraceScript, strconv.Itoa(pid), stall, out)
	cmd.Stdout = f
	cmd.Stderr = f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return unix.Kill(-cmd.Process.Pid, unix.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(f, "failed to start hook: %v\n", err)
		f.Close()
		cancel()
		return
	}
	log.Printf("Triggered launch agent trace %s (hook pid %d)", out, cmd.Process.Pid)
	go func() {
		defer cancel()
		defer f.Close()
		if err := cmd.Wait(); err != nil {
			_, _ = fmt.Fprintf(f, "hook exited: %v\n", err)
		}
	}()

	t.mu.Lock()
	t.outFile = out
	acked, line := t.acked, t.ackLine
	t.mu.Unlock()
	if acked {
		appendLine(out, line)
	}
}
