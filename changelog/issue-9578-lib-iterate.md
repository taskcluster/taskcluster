audience: developers
level: patch
reference: issue 9578
---
`@taskcluster/lib-iterate` has a new `allowOverlap` option (default `true`, the current behaviour). With `allowOverlap: false`, a handler that outlives its iteration is waited for instead of being called again while it is still running.
