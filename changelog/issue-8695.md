audience: users
level: patch
reference: issue 8695
---
When you specify `from` or `to`, the worker-manager `workerPoolErrorStats` API now omits days and hours with zero errors. The default response is unchanged.
