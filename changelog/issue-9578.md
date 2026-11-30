audience: deployers
level: patch
reference: issue 9578
---
The worker-manager provisioner now handles `SIGTERM`/`SIGINT`. It finishes the worker pool it is currently provisioning, skips the remaining pools and exits.
