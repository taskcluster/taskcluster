audience: worker-deployers
level: patch
---
The Go client, which Generic Worker and the `taskcluster` command use to download artifacts and objects, handles failed downloads better. The body of an error response is no longer written to the output, where part of it could remain after a successful retry if the artifact was shorter. Only the first 4 KiB of that body is kept in memory, and logged. An error is now returned, rather than a panic raised, when the last attempt gets no response, or when an expired download URL can't be renewed.
