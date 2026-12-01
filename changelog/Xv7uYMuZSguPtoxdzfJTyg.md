audience: deployers
level: patch
---
The UI now serves the hashed files under `/assets/` with `Cache-Control: public, max-age=31536000, immutable`, instead of a one-day `must-revalidate` lifetime. Browsers and CDNs can keep these files until a new build changes their names. All other successful UI responses, including `index.html`, `docs.html`, and `/static/env.js`, now send `Cache-Control: no-cache`, so browsers revalidate them and pick up new asset names after a deploy. A missing file under `/assets/` now returns a 404 instead of the UI's `index.html`, and `/assets/` responses now include the same security headers as the rest of the UI. Responses now also send `Vary: Accept-Encoding`, so caches keep the brotli, gzip, and uncompressed versions apart.
