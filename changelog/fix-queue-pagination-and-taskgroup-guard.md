audience: users
level: patch
---
Queue's `listProvisioners` endpoint now returns `continuationToken` for paginated responses, and `DependencyTracker.updateTaskGroupActiveSet` no longer throws when `get_task_group2` returns no rows for an expired or missing task group.
