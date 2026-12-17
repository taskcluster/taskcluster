//go:build multiuser

package main

import (
	"net"
	"os/exec"
)

// Preserve the existing macOS launch-agent behavior.
func waitSessionCommand(_ net.Conn, cmd *exec.Cmd, _ bool) error { return cmd.Wait() }
