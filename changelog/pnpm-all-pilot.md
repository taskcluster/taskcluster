audience: developers
level: silent
---
`pnpm lint:go`, `pnpm build:go` and `pnpm test:go` act on the directory they are run from, and `pnpm all` runs all three. `pnpm all` and `pnpm build:go` only support taskcluster-proxy so far.
