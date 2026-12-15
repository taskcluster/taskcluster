audience: developers
level: silent
---
`yarn lint:go` now runs golangci-lint for Linux, macOS and Windows (each generic-worker engine), so platform-specific code is linted in every package. The generic-worker and go CI tasks no longer run golangci-lint themselves.
