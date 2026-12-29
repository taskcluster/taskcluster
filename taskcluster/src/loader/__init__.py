from copy import deepcopy
import logging
from pathlib import Path

from taskgraph.util.templates import merge
from taskgraph.util.yaml import load_yaml


logger = logging.getLogger(__name__)


def services_and_libraries_loader(kind, path, config, parameters, loaded_tasks):
    for package in [d for d in Path(config["workspace"]).iterdir() if d.is_dir()]:
        task = merge(config.get("task-defaults", {}), {
            "name": package.name,
            "description": "package tests for {}".format(package.name),
            "run": {
                "command": "pnpm install --frozen-lockfile && " +
                "pnpm --filter @taskcluster/{}{} test".format(
                    config.get("prefix", ''),
                    package.name)
                }
            }, config.get("task-overrides", {}).get(package.name, {}))
        logger.debug("Generating tasks for {} {}".format(kind, package.name))
        yield task


def products_loader(kind, path, config, parameters, loaded_tasks):
    """Generate a task for each product in .products.yml on each platform that
    it ships for and that the kind's `platforms` has an environment for."""
    platforms = load_yaml(".platforms.yml")
    for directory, product in load_yaml(".products.yml").items():
        shipped = platforms.get(product["platforms"], [])
        environments = {p: e for p, e in config["platforms"].items() if p in shipped}
        if not environments:
            raise ValueError(
                f".products.yml: CI can't test {directory} on any platform under "
                f"{product['platforms']!r} in .platforms.yml"
            )
        name = Path(directory).name
        for platform, environment in environments.items():
            command = f"cd {directory} && pnpm all --host-only"
            if platform.startswith("windows/"):
                windows_directory = directory.replace("/", "\\")
                command = [f"cd {windows_directory}", "call pnpm all --host-only"]
            logger.debug("Generating {} task for {} on {}".format(kind, name, platform))
            # merge only copies its first argument, and the products share the rest
            yield merge(config.get("task-defaults", {}), deepcopy(environment), {
                "name": "{}-{}".format(name, platform.replace("/", "-")),
                "description": "lint, build and test {} on {}".format(name, platform),
                "run": {"command": command},
            })
