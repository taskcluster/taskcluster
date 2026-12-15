audience: developers
level: silent
---
The `internal-libraries-macos` and `internal-libraries-windows` CI tasks no longer run golangci-lint, which `lint-golang` already runs for every OS; they had been failing because the golangci-lint download was removed.
