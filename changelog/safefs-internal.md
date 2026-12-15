audience: developers
level: silent
reference: bug 2102789
---
Moved `safefs` from `workers/generic-worker/safefs` to `internal/safefs`, so that worker-runner can use it too, and added `safefs.TrustCurrentUserForTests` for tests of packages that use it.
