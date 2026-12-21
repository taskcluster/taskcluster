audience: worker-deployers
level: patch
---
Generic Worker (macOS multiuser, with `headlessTasks: false`): each task command now starts up to 500ms sooner. The worker used to wait half a second before its first attempt to connect to the task user's launch agent.
