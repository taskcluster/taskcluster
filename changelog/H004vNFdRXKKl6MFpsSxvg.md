audience: users
level: patch
---
Both the sync and async python clients will now report the HTTP status and the first 1024 characters of the error body in `TaskclusterRestFailure` when the response isn't a 401, a 500, or a JSON object with a message field
