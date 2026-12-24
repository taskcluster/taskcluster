audience: deployers
level: minor
reference: issue 9714
---

The GitHub service now forgets an installation when the GitHub App is uninstalled or suspended. The daily `sync` cron also removes installations that no longer exist on GitHub, and no longer stops after the first 30.
