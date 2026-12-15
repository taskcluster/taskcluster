audience: deployers
level: patch
reference: issue 9667
---

Queue metrics no longer keep reporting the last pending/claimed/worker counts for task queues that have disappeared.
Worker Manager provisioning and scan gauges now drop stale series after each collection pass. The workers-seen gauge reports the total across worker groups in each pool for each provider.
