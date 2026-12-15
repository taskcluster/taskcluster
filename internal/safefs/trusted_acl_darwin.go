package safefs

// checkNoExtendedACL doesn't detect ACLs on macOS yet: neither
// golang.org/x/sys nor the standard library exposes the calls needed without
// cgo.
func checkNoExtendedACL(fd int, path string) error {
	return nil
}
