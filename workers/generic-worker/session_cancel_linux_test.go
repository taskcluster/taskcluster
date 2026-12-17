//go:build multiuser

package main

import (
	"net"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestSessionAgentCancellation(t *testing.T) {
	for _, mode := range []string{"request", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			server, client := net.Pipe()
			defer server.Close()
			defer client.Close()
			cmd := exec.Command("/bin/sleep", "60")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- waitSessionCommand(server, cmd, true) }()
			if mode == "request" {
				if _, err := client.Write([]byte{'C'}); err != nil {
					t.Fatal(err)
				}
			} else {
				client.Close()
			}
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("expected the command to be killed")
				}
				if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
					t.Fatalf("unexpected process status: %v", cmd.ProcessState)
				}
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
				t.Fatal("agent did not stop and reap the task")
			}
		})
	}
}
