audience: deployers
level: major
---
The Taskcluster monoimage no longer includes Yarn. Before upgrading, replace any custom `yarn <script>` commands in the image with `pnpm run <script>`. The bundled `script/*` commands already use pnpm.

If you build the monoimage yourself, enable BuildKit and use Dockerfile syntax 1.20 or later.
