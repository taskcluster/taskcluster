audience: users
level: patch
reference: bug 2103287
---
Generic Worker (Linux, macOS): a task that is cancelled, or exceeds its `maxRunTime`, while generic-worker is looking up the program of one of its commands in the task's `PATH` is now aborted straight away, rather than once the lookup completes or times out.
