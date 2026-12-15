// Command trustoutsidetests calls safefs.TrustCurrentUserForTests outside a
// test binary, which must panic.
package main

import "github.com/taskcluster/taskcluster/v118/internal/safefs"

func main() {
	safefs.TrustCurrentUserForTests()
}
