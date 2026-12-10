audience: developers
level: silent
---
`yarn lint:go` now also checks `goimports` formatting and `go mod tidy`, replacing the separate `generic-worker-format-source` task and the tidy checks repeated in other Go tasks. The `lint-python` task now runs `yarn lint:py`, which runs a pinned flake8 through `uvx`. Removed the unused `workers/generic-worker/build.cmd`, `tools/taskcluster-proxy/build.sh` and `tools/taskcluster-proxy/gotestcover.sh`, and renamed `tools/taskcluster-proxy/dockerbuild.sh` (which does not use Docker) to `build.sh`, matching livelog and worker-runner.
