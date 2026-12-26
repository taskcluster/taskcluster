audience: developers
level: patch
reference: issue 4697
---
The Go Object client now sends `Content-Length` on `putUrl` uploads, including retries.
This fixes uploads to storage backends that reject chunked requests.
