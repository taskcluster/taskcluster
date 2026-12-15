level: patch
audience: users
reference: issue 6574
---
The GitHub service's `renderTaskclusterYml` endpoint no longer returns a 500 when the `fakeEvent` overrides leave out data the event needs; it responds with an `InputError` instead.
