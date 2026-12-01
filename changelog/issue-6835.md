level: patch
audience: users
reference: issue 6835
---
After creating a hook whose ID contains a `/`, the UI now redirects to the new hook's page instead of a 404 page. The hook ID is now URL-encoded in the redirect, as it already was in the hooks list.
