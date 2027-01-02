level: patch
audience: users
reference: issue 9485
---
Login endpoints now return HTTP 400 instead of HTTP 500 when a request body is rejected by the JSON parser.
