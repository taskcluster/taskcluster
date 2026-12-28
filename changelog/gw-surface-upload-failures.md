audience: worker-deployers
level: patch
reference: issue 9734
---
When generic-worker can't upload a reserved artifact (the backing log, Chain of Trust files or RDP info), it now reports the failure to Sentry, and no longer resolves the run as `failed` just because the task had already failed. If the artifact's content couldn't be uploaded (e.g. the S3 PUT failed), the run resolves as `exception/worker-shutdown` so the Queue retries the task, and the worker stops claiming tasks and exits with `INTERNAL_ERROR` once its running tasks finish, so pools with `shutdownMachineOnInternalError` replace it. Other failures (e.g. from the Queue) resolve as `exception/internal-error`.

A panic in a task is reported to Sentry and worker-runner again, and also makes the worker exit with `INTERNAL_ERROR`. Errors such as timeouts or an unexpected EOF from the Queue when creating an artifact now resolve the run as `exception/resource-unavailable` instead of panicking.
