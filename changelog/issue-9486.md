audience: users
level: patch
reference: issue 9486
---
If GitHub is unavailable, the badge, repository and latest status endpoints now return a 500 response that identifies the failed lookup.
