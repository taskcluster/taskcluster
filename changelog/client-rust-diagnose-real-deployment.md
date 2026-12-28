audience: developers
level: silent
---
The Rust client's integration tests against a real deployment now show the HTTP status, headers and body when a direct GET gets an unexpected response, so an intermittent failure can be diagnosed from the log.
