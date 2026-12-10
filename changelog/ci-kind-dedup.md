audience: developers
level: silent
---
Go CI tasks on generic-worker now use `run.using: go`, which sets up Go and checks out the revision on Linux, macOS and Windows, instead of repeating that script in each task. The `generic-worker-windows-worker-runner` task now also runs golangci-lint on worker-runner and taskcluster-proxy for Windows.
