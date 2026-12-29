package trust

import "golang.org/x/sys/windows"

// privileged reports whether the process runs as SYSTEM, as the
// worker-runner service does. An elevated Administrator doesn't count: the
// private files worker-runner writes would be owned by that user, which the
// checks don't trust, so it would refuse them on the next start.
func privileged() bool {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	return user.User.Sid.IsWellKnown(windows.WinLocalSystemSid)
}
