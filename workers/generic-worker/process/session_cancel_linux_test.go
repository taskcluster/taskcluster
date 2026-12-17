//go:build multiuser

package process

import (
	"net"
	"os/exec"
	"testing"
)

func TestSessionCancellationDoesNotSignalReportedPID(t *testing.T) {
	t.Setenv("GW_SESSION_AGENT", "1")
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	cmd := &Command{Cmd: &exec.Cmd{}, conn: client, abort: make(chan struct{}), result: &Result{Pid: 1}}
	done := make(chan error, 1)
	go func() { _, err := cmd.Kill(); done <- err }()
	var msg [1]byte
	if _, err := server.Read(msg[:]); err != nil {
		t.Fatal(err)
	}
	if msg[0] != 'C' {
		t.Fatalf("unexpected cancellation byte %q", msg[0])
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
