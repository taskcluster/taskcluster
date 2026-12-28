audience: worker-deployers
level: patch
---
The macOS launch agent (multiuser workers with `headlessTasks: false`) now logs one line per task command (program path, working directory and PID) and any errors, instead of about ten lines of protocol detail. `generic-worker` no longer logs "Setting exit code" for every command.
