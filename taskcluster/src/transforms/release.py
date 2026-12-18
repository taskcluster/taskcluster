from taskgraph.transforms.base import TransformSequence
from taskgraph.util.yaml import load_yaml

from ..constants import (
    RELEASE_DEADLINE,
    RELEASE_NOTIFY,
    RELEASE_SECRET_PREFIX,
    RELEASE_SECRETS,
    STAGING_RELEASE_SECRET_PREFIX,
    STAGING_RELEASE_SECRETS,
)
from ..release import release_info, toolchain_setup

transforms = TransformSequence()


def skip_unused_ci_images(config, tasks):
    """On releases, build only images pulled in by an actual dependency."""
    release = release_info(config.params["head_ref"], config.params["tasks_for"], config.params["project"])
    for task in tasks:
        if release:
            task["always-target"] = False
        yield task


@transforms.add
def select_release_tasks(config, tasks):
    """Generate release tasks only for release or staging-release pushes, and
    give every one the shared version environment, deadline and requirement."""
    info = release_info(
        config.params["head_ref"], config.params["tasks_for"], config.params["project"]
    )
    for task in tasks:
        release_only = task.pop("release-only", False)
        if info is None or (info.staging and release_only):
            continue
        task.setdefault("attributes", {})["only-on"] = (
            "staging-release" if info.staging else "release"
        )
        task["deadline-after"] = RELEASE_DEADLINE
        task["requires"] = "all-completed"
        # Staging releases send no email: the staging-releases project has no
        # notify scopes (createTask would be rejected) and staging runs are
        # developer-watched. Strip any statically declared email routes too.
        if info.staging and "routes" in task:
            task["routes"] = [
                r for r in task["routes"] if not r.startswith("notify.email.")
            ]
        if "worker" in task:
            if not info.staging:
                # Email on failure right away: a failed build leaves
                # release-notify unscheduled until its deadline, so on-resolved
                # there is not enough. (on-exception also fires for auto-retried
                # worker losses.)
                routes = task.setdefault("routes", [])
                routes += [
                    f"{RELEASE_NOTIFY}.on-failed",
                    f"{RELEASE_NOTIFY}.on-exception",
                ]
            env = task["worker"].setdefault("env", {})
            env["RELEASE_VERSION"] = info.version
            env["RELEASE_REPO"] = info.repo
            if info.staging:
                env["STAGING"] = "1"
        yield task


@transforms.add
def add_artifact_mounts(config, tasks):
    """Mount build artifacts for generic-worker to download before the task
    runs: `mount-artifacts` maps a dependency key to artifact names, and each
    artifact is mounted at release-artifacts/<basename> in the task directory."""
    for task in tasks:
        mounts = [
            {
                "file": f"release-artifacts/{name.rsplit('/', 1)[-1]}",
                "content": {"artifact": name, "task-id": {"task-reference": f"<{dep}>"}},
            }
            for dep, names in task.pop("mount-artifacts", {}).items()
            for name in names
        ]
        if mounts:
            worker = task.setdefault("worker", {})
            worker["mounts"] = worker.get("mounts", []) + mounts
        yield task


toolchain = TransformSequence()


@toolchain.add
def add_toolchain(config, tasks):
    """Install only what each task opts into: `release-toolchains` (subset of
    go, rust, node, uv) and `pnpm-install` (`pnpm install` of the
    infrastructure/tooling dependencies, needs node). Runs after
    select_release_tasks, so this is a release or staging push.

    Tasks run as their own task user, so they can't leave anything behind for
    later tasks on the same worker. Only the image builds and pushes set
    `run-task-as-current-user`, since docker needs root."""
    info = release_info(
        config.params["head_ref"], config.params["tasks_for"], config.params["project"]
    )
    for task in tasks:
        install, mounts = toolchain_setup(
            task.pop("release-toolchains", []),
            pnpm_install=task.pop("pnpm-install", False),
            staging=info.staging,
        )
        task["run"]["install"] = install
        worker = task.setdefault("worker", {})
        worker["mounts"] = mounts + worker.get("mounts", [])
        worker["taskcluster-proxy"] = True
        yield task


secret = TransformSequence()


@secret.add
def add_release_secret(config, tasks):
    """Grant each task only the secret its `release-secret` key names, and tell
    it which one in RELEASE_SECRET. Staging tasks that read no secret get none."""
    info = release_info(
        config.params["head_ref"], config.params["tasks_for"], config.params["project"]
    )
    for task in tasks:
        name = task.pop("release-secret")
        if name not in RELEASE_SECRETS:
            raise ValueError(
                f"{task['name']} has release-secret {name!r}; use one of {sorted(RELEASE_SECRETS)}"
            )
        if info.staging and name not in STAGING_RELEASE_SECRETS:
            yield task
            continue
        prefix = STAGING_RELEASE_SECRET_PREFIX if info.staging else RELEASE_SECRET_PREFIX
        secret_name = f"{prefix}/{name}"
        task.setdefault("scopes", []).append(f"secrets:get:{secret_name}")
        task["worker"].setdefault("env", {})["RELEASE_SECRET"] = secret_name
        yield task


depend_on_all = TransformSequence()


@depend_on_all.add
def depend_on_kind_dependencies(config, tasks):
    """Make a task depend on every task of its kind-dependencies (used by the
    gate and notify tasks, so new builds or publishes are covered automatically)."""
    for task in tasks:
        deps = task.setdefault("dependencies", {})
        for label in sorted(config.kind_dependencies_tasks):
            deps[label] = label
        yield task


def expire_build_outputs(config, tasks):
    """Set per-artifact expiry on the generated Generic Worker payload."""
    for task in tasks:
        staging = task["attributes"]["only-on"] == "staging-release"
        expires = {"relative-datestamp": "14 days" if staging else "30 days"}
        payload = task["task"]["payload"]
        output = next(a for a in payload["artifacts"] if a["name"] == "public/build")
        if task["label"].startswith("release-build-image-"):
            # build-image.sh writes all three files together. Only the archive
            # should expire early, so upload the files individually.
            image = task["label"].removeprefix("release-build-image-")
            payload["artifacts"].remove(output)
            for suffix in ("tar.gz", "digest", "tag"):
                artifact = {
                    "type": "file",
                    "path": f"{output['path']}/{image}.{suffix}",
                    "name": f"{output['name']}/{image}.{suffix}",
                }
                if suffix == "tar.gz":
                    artifact["expires"] = expires
                payload["artifacts"].append(artifact)
        else:
            output["expires"] = expires
        yield task


pin_mount_sha256 = TransformSequence()

TOOLCHAIN_SHA256_FILE = "toolchain-sha256.yml"


@pin_mount_sha256.add
def add_mount_sha256(config, tasks):
    """Pin every downloaded mount (content with a url) to the sha256 recorded in
    toolchain-sha256.yml; generic-worker refuses content that does not match.
    Runs after taskgraph.transforms.task, on the generated payload. Artifact
    mounts (content with a taskId) are left alone."""
    hashes = load_yaml(config.graph_config.root_dir, TOOLCHAIN_SHA256_FILE) or {}
    for task in tasks:
        for mount in task["task"].get("payload", {}).get("mounts", []):
            content = mount.get("content", {})
            url = content.get("url")
            if not url:
                continue
            if url not in hashes:
                raise ValueError(
                    f"{task['label']} downloads {url}, which has no sha256 in "
                    f"taskcluster/{TOOLCHAIN_SHA256_FILE}; "
                    "add the archive's published sha256 there"
                )
            content["sha256"] = hashes[url]
        yield task
