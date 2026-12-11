audience: developers
level: patch
---
The monorepo now uses pnpm 12 instead of Yarn. Install dependencies with `pnpm install` (corepack provides the version pinned in `package.json`) and run scripts with `pnpm <script>`, for example `pnpm generate` or `pnpm --filter @taskcluster/queue test`. The `script/*` commands in the monoimage now run through pnpm, and the image no longer includes Yarn.

Dependencies used only by `infrastructure/tooling` now live in its own `package.json` (`@taskcluster/tooling`), and the meta tests check them there. CI tasks that only run tooling, such as the changelog checks and release steps, install just those dependencies, and CI task logs now show `pnpm install` output.
