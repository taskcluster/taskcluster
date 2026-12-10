audience: developers
level: silent
---
Removed unused and outdated dependencies and workarounds. Dropped `iterall` in favor of the built-in `Symbol.asyncIterator`. Dropped `node-fetch` so Octokit uses Node's built-in `fetch`. Removed unused dev dependencies from `clients/client` and `clients/client-test`. Removed the leftover `DEBUG: base:app` setting from the service CI tasks, and the unused `heroku-run-build-script` flag. Moved the generic-worker test image to Debian trixie. Fixed broken links in the reference guide.
