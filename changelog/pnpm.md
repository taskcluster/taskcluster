audience: developers
level: patch
---
The monorepo now uses pnpm 12 instead of Yarn. Install dependencies with `pnpm install` (corepack provides the version pinned in `package.json`) and run scripts with `pnpm <script>`, for example `pnpm generate` or `pnpm --filter @taskcluster/queue test`. The `script/*` commands in the monoimage now run through pnpm, and the image no longer includes Yarn.
