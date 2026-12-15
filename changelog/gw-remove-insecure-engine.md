audience: worker-deployers
level: major
---
Generic Worker: the insecure engine has been removed, so multiuser is the only engine, and `generic-worker-insecure-*` binaries are no longer released.

Workers still on the insecure engine should move to the multiuser engine (`generic-worker-multiuser-*` binaries), running generic-worker as root. With worker config `headlessTasks: true`, task users get no desktop session and the worker doesn't reboot between tasks, which also allows `capacity` greater than 1. Tasks that must run as the worker's own user can use payload feature `runTaskAsCurrentUser` (worker config `enableRunTaskAsCurrentUser`, capacity 1, and task scope `generic-worker:run-task-as-current-user:<provisionerId>/<workerType>`). Payloads that were valid on the insecure engine are valid on multiuser; see [Engines](https://docs.taskcluster.net/docs/reference/workers/generic-worker/engines).
