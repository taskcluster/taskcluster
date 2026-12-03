audience: deployers
level: patch
reference: issue 9626
---
Web services now shut down gracefully on `SIGTERM`: requests in progress are allowed to finish (for up to 60 seconds) instead of having their connections closed immediately. Pending queue `claimWork` long-polls return an empty `tasks` list right away, so workers poll again against another instance.
