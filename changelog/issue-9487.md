audience: users
level: patch
reference: issue 9487
---
generic-worker's macOS multiuser launch agent and worker now exchange `Result.SystemError` as a
JSON string in a new additive field (keeping `SystemError` null on the wire), so a non-nil system
error no longer causes `bad JSON: cannot unmarshal object into Go struct field Result.SystemError`
or panics the worker. The original error text is preserved for new workers, and legacy launch
agent frames are still accepted.
