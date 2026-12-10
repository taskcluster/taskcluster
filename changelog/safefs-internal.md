audience: developers
level: silent
reference: bug 2102789
---
Moved `safefs` from `workers/generic-worker/safefs` to `internal/safefs`, so that worker-runner can use it too, and added `safefs.TrustCurrentUserForTests` for tests of packages that use it. The generic-worker test tasks now also run the `internal/safefs` tests, since the internal libraries job only runs on Linux.
