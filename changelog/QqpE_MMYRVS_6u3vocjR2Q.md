audience: users
level: major
---
Timestamps validated as `date-time` (or `time`) by taskcluster APIs must now include an explicit timezone (e.g. `2026-12-01T10:00:00Z` or `2026-12-01T10:00:00+01:00`). Values without a timezone, such as `2026-12-01T10:00:00`, were previously interpreted in whatever timezone the service happened to run in, making them ambiguous; they are now rejected with a 400 error.

This affects, amongst others, `created`, `deadline` and `expires` in `queue.createTask`, `expires` in `queue.createArtifact`, `auth.createClient`/`auth.updateClient`, `index.insertTask`, `secrets.set`, as well as hook trigger payloads validated against a `triggerSchema` that uses these formats
