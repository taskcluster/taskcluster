audience: developers
level: silent
reference: bug 2102789
---
`internal/safefs` is now also tested as root on Linux, and with the race detector on Linux, macOS and Windows, as it was before it moved out of generic-worker. `safefs.TrustCurrentUserForTests` now panics outside a test binary.
