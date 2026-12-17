# Experimental Linux desktop session agent

This prototype has not yet been validated in a graphical session. It forwards
non-headless multiuser commands to an agent started inside the task user's graphical login.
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

**Prototype:** Cancellation and worker disconnect stop the task's process group.
Agent death or descendants that leave the group can leave processes running until
reboot. Before production use, validate desktop readiness before claiming work, GNOME
session membership and polkit behavior, resource accounting, and recovery and
reboot after agent failure.

A task can interfere with the session agent. The socket protocol and agent logs
can disclose command environments to the task user, so those must contain only
data intended for that user.
