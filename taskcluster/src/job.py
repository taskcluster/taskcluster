from typing import Union

from taskgraph.transforms.run import run_task_using
from taskgraph.util.schema import Schema


class BareSchema(Schema, forbid_unknown_fields=False):
    using: str
    command: Union[str, list[str]]
    install: Union[str, list[str], None] = None
    clone: bool = True


bare_defaults = {
    "clone": True,
}


# "docker-worker" here names the payload format emitted by these transforms;
# the tasks run on generic-worker, which accepts docker-worker payloads via d2g.
@run_task_using("docker-worker", "bare", schema=BareSchema, defaults=bare_defaults)
def bare_docker_worker(config, job, taskdesc):
    run = job["run"]
    worker = taskdesc['worker'] = job['worker']

    params = config.params
    command = []
    if run.get("clone"):
        # A clone normally takes under a minute, but can stall until the task
        # times out, so limit each attempt and retry.
        clone_cmd = "git config --global --add safe.directory /builds/worker/checkouts/taskcluster; " \
                   "[ ! -d /builds/worker/checkouts/taskcluster/.git ] && for attempt in 1 2 3; do " \
                   "timeout 180 git clone --quiet --depth=20 --no-single-branch " \
                   "{} /builds/worker/checkouts/taskcluster && break; " \
                   "echo \"git clone attempt $attempt failed or timed out\"; " \
                   "rm -rf /builds/worker/checkouts/taskcluster; " \
                   "done; ".format(params["head_repository"])
        command.extend([
            clone_cmd,
            "cd /builds/worker/checkouts/taskcluster && ",
            "git config advice.detachedHead false && ",
            "git fetch {} {} && ".format(params["head_repository"], params["head_rev"]),
            "git checkout -f {} && ".format(params["head_rev"]),
            "git reset --hard {} && ".format(params["head_rev"]),
            # Cached node_modules may link to a different pnpm store across trust levels.
            "git clean -fdx && ",
        ])
    if run.get("install"):
        command.append(run.get("install").format(**params) + " && ")
    command.append(run["command"].format(**params))

    worker["command"] = ["/bin/bash", "-ec", "".join(command)]


# Go toolchain environment and checkout of the revision under test, for
# `using: go`. The kind provides the Go mount (and, on Windows, MinGit in
# `git`). These go through str.format(**params), so literal braces are doubled.
GO_SETUP_POSIX = """\
set -vx
export CGO_ENABLED=0
export GOROOT="$(pwd)/$GO_VERSION/go"
export GOPATH="$(pwd)/gopath$GO_RELEASE"
export PATH="${{GOPATH}}/bin:${{GOROOT}}/bin:$(pwd)/bin:${{PATH}}"
git --version
go version
go env
git config --global --add safe.directory "$(pwd)/taskcluster"
if [ ! -d taskcluster/.git ]; then
  git clone {head_repository} taskcluster
fi
cd taskcluster
git config advice.detachedHead false
git fetch {head_repository} "${{GITHUB_SHA}}"
git checkout -f "${{GITHUB_SHA}}"
git reset --hard "${{GITHUB_SHA}}"
git clean -fd
"""

GO_SETUP_WINDOWS = [
    "set CGO_ENABLED=0",
    r"set GOROOT=%CD%\%GO_VERSION%\go",
    r"set GOPATH=%CD%\gopath%GO_RELEASE%",
    r"set PATH=%CD%\git\cmd;%GOPATH%\bin;%GOROOT%\bin;%CD%\bin;%PATH%",
    "git version",
    "go version",
    "go env",
    "git config --global core.autocrlf false",
    r'git config --global --add safe.directory "%CD:\=/%/taskcluster"',
    r"if not exist taskcluster\.git git clone {head_repository} taskcluster",
    "cd taskcluster",
    "git config advice.detachedHead false",
    "git fetch {head_repository} %GITHUB_SHA%",
    "git checkout -f %GITHUB_SHA%",
    "git reset --hard %GITHUB_SHA%",
    "git clean -fd",
]


class GoSchema(Schema, forbid_unknown_fields=False):
    using: str
    command: Union[str, list[str]]
    install: Union[str, list[str], None] = None


def _generic_worker_command(config, job, taskdesc, setup):
    """Set the payload command: setup, then install, then command. Posix
    tasks run them as one bash script; Windows tasks run each list item as a
    separate command."""
    run = job['run']
    worker = taskdesc['worker'] = job['worker']
    is_win = worker['os'] == 'windows'

    params = config.params
    command = [c.format(**params) for c in setup]
    for key in ("install", "command"):
        value = run.get(key)
        if isinstance(value, list):
            command.extend([c.format(**params) for c in value])
        elif value:
            command.append(value.format(**params))

    if is_win:
        worker["command"] = command
    else:
        worker["command"] = [["/bin/bash", "-ec", "\n".join(command)]]


@run_task_using("generic-worker", "bare", schema=BareSchema, defaults=bare_defaults)
def bare_generic_worker(config, job, taskdesc):
    _generic_worker_command(config, job, taskdesc, [])


@run_task_using("generic-worker", "go", schema=GoSchema)
def go_generic_worker(config, job, taskdesc):
    is_win = job['worker']['os'] == 'windows'
    setup = GO_SETUP_WINDOWS if is_win else [GO_SETUP_POSIX]
    _generic_worker_command(config, job, taskdesc, setup)
