audience: developers
level: silent
---
generic-worker's multiuser tests in Docker mode (`pnpm test:generic-worker:docker`) now work from git worktrees, rebuild their image when `Dockerfile.test` changes, pass all `go test` flags (including `-race` and `-run 'A|B'`) through to the container, and run in CI.
