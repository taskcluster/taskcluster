level: patch
audience: deployers
---
Fix worker-manager's AWS provider backoff. Throttled requests were never retried and were marked as failures, which were then ignored
