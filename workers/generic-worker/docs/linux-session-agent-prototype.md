# Experimental Linux desktop session agent

This is a local prototype, not ready for deployment. It forwards non-headless
multiuser commands to an agent started inside the task user's graphical login.
Set `GW_SESSION_AGENT=1` in the root worker's environment. Start the same
multiuser binary with `launch-agent` from the task user's GNOME session. The
socket is `/run/user/<uid>/generic-worker-session-agent.sock`. The agent uses
its own display, Wayland, Xauthority, runtime directory, and session bus values
when launching a command. Worker credentials and signing keys must remain
root-only, and must never be included in a task command's environment.

For a fixed pre-existing task user, the existing non-headless workaround uses
`next-task-user.json` in the worker working directory and `numberOfTasksToRun: 1`.
This is not a new supported fixed-user mode. Configure the existing desktop
login separately. The session agent must run as that same user.

**Do not deploy this prototype:** cancellation is handled by the unprivileged
agent when requested or when the worker connection closes. Process-group
cleanup does not catch descendants that create a new session, and an agent
crash or SIGKILL can leave tasks behind. Peer and lifecycle handling, protocol
hardening, resource monitoring, and security review are required. A task can interfere with the session agent. The existing socket
protocol and agent logs can disclose command environments to the task user, so
those must contain only data intended for the task user. Validate the login
session, X11, Wayland, and polkit behavior on a disposable test environment.
