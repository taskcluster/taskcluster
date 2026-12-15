audience: worker-deployers
level: minor
reference: issue 9449
---

Reregister worker no longer refuses workers whose launch config was archived, so pool updates let them drain via `shouldWorkerTerminate`. It is now refused only when the worker pool has been deleted.
