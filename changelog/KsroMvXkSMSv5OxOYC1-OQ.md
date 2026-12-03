audience: users
level: patch
---
Fix several bugs in the JSON schema viewer used throughout the documentation. Nested `$ref`s are now resolved against the right document, `$ref`s pointing to other `$ref`s can be expanded, expanding a `$ref` no longer shows the property name or required marker of another place it's used, and `allOf`/`anyOf`/`oneOf`/`not` next to a `type` are no longer hidden.
