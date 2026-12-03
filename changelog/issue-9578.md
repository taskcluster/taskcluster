audience: deployers
level: patch
reference: issue 9578
---
Worker-manager provisioner improvements to avoid interrupted provisioning loops:

* On `SIGTERM`/`SIGINT` it finishes the worker pool in progress, skips the rest and exits (Kubernetes still kills it after `terminationGracePeriodSeconds`, 210s).
* A loop running longer than 5 minutes is waited for instead of failing with "provision loop interference". A slow loop that keeps finishing worker pools is given up on after ~50 minutes; a stuck one (no worker pool finished in 10 minutes) after ~12 minutes.
* The deployment uses the `Recreate` strategy, so old and new pods never provision at the same time. This leaves a short provisioning gap during rollouts.
