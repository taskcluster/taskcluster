audience: worker-deployers
level: major
reference: issue 9685
---
Worker-manager's `removeWorker` accepts an optional `reason` query parameter, whose only supported value is `preempted`. Worker-runner sets it when Google, AWS or Azure is reclaiming a spot instance. The `workerRemoved` event then has the reason `workerManager.removeWorker API call: preempted`, so preempted workers can be told apart from workers that shut down on their own.

This is a major change only because it adds a `reason` argument to `removeWorker` in the Go and Rust clients. Pass `""` (Go) or `None` (Rust) to keep the previous behavior.
