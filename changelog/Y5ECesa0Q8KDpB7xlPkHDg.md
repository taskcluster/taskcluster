audience: users
level: patch
---
The GitHub service no longer triggers tasks for a `/taskcluster` comment with only whitespace after the keyword on that line. Previously this produced an empty `event.taskcluster_comment` or used the text of a later line as the command
