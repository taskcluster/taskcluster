package trust

import "golang.org/x/sys/windows"

// privileged reports whether the process has an elevated token, as SYSTEM
// and elevated Administrators do.
func privileged() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
