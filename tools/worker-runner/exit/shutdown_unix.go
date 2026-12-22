//go:build linux || darwin

package exit

import "os/exec"

// Shutdown spawns the "shutdown -h now" command to halt the machine
func Shutdown() error {
	return exec.Command("/sbin/shutdown", "-h", "now").Run() //nolint:forbidigo // absolute path
}
