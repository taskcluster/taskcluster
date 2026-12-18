audience: users
level: patch
reference: issue 9481
---
Creating or updating a hook now returns a 400 error if its `triggerSchema` cannot compile.
This catches unknown schema keywords before the hook misses any events.
