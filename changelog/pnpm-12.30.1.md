audience: developers
level: patch
---
Taskcluster now uses pnpm 12.30.1 directly. If Corepack manages your pnpm command, run `corepack disable pnpm` first. Install pnpm with `npm install -g "pnpm@$(cat .pnpm-version)"` from the repository root. The `upgrade:node` command no longer accepts `--corepack`.
