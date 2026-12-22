//go:build darwin || linux

package trust

import "os"

func privileged() bool {
	return os.Geteuid() == 0
}
