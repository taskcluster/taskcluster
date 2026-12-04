level: patch
audience: users
reference: issue 9483
---
The GitHub service's `repository`, `latest` and `badge` endpoints no longer return a 500 when GitHub refuses to create an installation token (for example after the app was uninstalled); they respond as if the app is not installed.
