level: patch
audience: users
reference: issue 9483
---
The GitHub service's `repository`, `latest` and `badge` endpoints no longer fail with a 500 `HttpError: Not Found` when GitHub refuses to create an installation token for the owner (for example after the app was uninstalled). They now respond as if the app is not installed: `{installed: false}`, a 404, and the "new repo" badge respectively.
