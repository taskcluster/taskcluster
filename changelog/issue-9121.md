audience: developers
level: patch
reference: issue 9121
---
The GitHub service now publishes push events to Pulse even when the head commit contains
`[ci skip]` or `[skip ci]`. Changes to `.taskcluster.yml` can still be detected, but the
push does not create tasks.
