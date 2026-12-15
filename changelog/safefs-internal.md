audience: developers
level: silent
reference: bug 2102789
---
Moved `safefs` from `workers/generic-worker/safefs` to `internal/safefs`, so that worker-runner can use it too, and added `safefs.TrustCurrentUserForTests` for tests of packages that use it. The internal Go libraries are now also tested and linted on macOS (as root) and Windows (as SYSTEM), in new `go-internal-libraries-macos` and `go-internal-libraries-windows` tasks.
