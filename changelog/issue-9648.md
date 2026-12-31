audience: users
level: patch
reference: issue 9648
---
The Pulse messages UI now waits for an automatic WebSocket reconnect to succeed before
showing an error, so a transient connection drop that recovers quickly no longer displays
"WebSocket closed unexpectedly (code 1006)". Errors still appear when reconnecting fails or
does not recover within 10 seconds, and those connection errors are cleared once the
subscription recovers; server errors are still shown immediately.
