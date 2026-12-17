//go:build multiuser

package main

import (
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// waitSessionCommand waits for the agent's child. The worker can request
// cancellation by writing a byte; a lost connection has the same effect.
// Keep the exited child unreaped until cancellation can no longer signal its
// process group. This prevents signalling a recycled PID/process-group ID.
func waitSessionCommand(conn net.Conn, cmd *exec.Cmd, group bool) error {
	var mu sync.Mutex
	done := false
	go func() {
		var b [1]byte
		_, _ = io.ReadFull(conn, b[:])
		mu.Lock()
		defer mu.Unlock()
		if done {
			return
		}
		if group {
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
				log.Printf("cancel process group: %v", err)
			}
		} else if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			log.Printf("cancel process: %v", err)
		}
	}()
	var info unix.Siginfo
	var err error
	for {
		err = unix.Waitid(unix.P_PID, cmd.Process.Pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if err != unix.EINTR {
			break
		}
	}
	mu.Lock()
	done = true
	mu.Unlock()
	// No cancellation can signal after done; the PID remains reserved until
	// Wait reaps the child and records its status and resource usage.
	waitErr := cmd.Wait()
	if err != nil {
		log.Printf("waiting for session command before reaping: %v", err)
	}
	return waitErr
}
