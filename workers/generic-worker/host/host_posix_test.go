//go:build darwin || linux

package host

func failingCommand() []string {
	return []string{"/bin/sh", "-c", "echo kaboom; exit 1"}
}

func successfulCommand() []string {
	return []string{"/bin/sh", "-c", "exit 0"}
}
