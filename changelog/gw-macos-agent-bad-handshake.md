audience: worker-deployers
level: patch
---
On macOS multiuser workers with `headlessTasks: false`, the launch agent now rejects a request that has no command, or doesn't come with the file descriptors it needs. Before, such a request crashed the agent, which launchd then restarted.
