audience: worker-deployers
level: patch
---
Generic Worker, Worker Runner, taskcluster-proxy and the Go client now retry requests that get an HTTP 429 (too many requests) response, with exponential backoff, as they already did for 5xx responses. For example, a task that mounts content from a URL no longer fails at the first 429.
