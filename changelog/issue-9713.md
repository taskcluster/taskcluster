audience: worker-deployers
level: patch
reference: issue 9713
---
Generic-worker no longer panics when a task reclaim races taskcluster-proxy shutdown. Stopping the proxy feature now waits for any credential refresh in progress, as it did before v98.0.0, and a failed refresh is logged to the task log instead of crashing the worker.
