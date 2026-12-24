audience: users
level: patch
reference: issue 7313
---
Worker pool errors are now recorded, and shown in the UI, when the worker pool has `emailOnError` set and the notification email cannot be sent. Previously such errors were dropped.
