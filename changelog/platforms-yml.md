audience: developers
level: silent
---
The platforms Taskcluster ships are now listed once, in `.platforms.yml`. The release tooling reads it, `pnpm generate` writes the goreleaser targets and the generic-worker support tiers page from it, and `pnpm test:meta` checks that the Go build scripts match it.
