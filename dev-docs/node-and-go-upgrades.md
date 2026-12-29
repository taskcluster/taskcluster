Taskcluster tries to use the LTS release of Node.js (see
[release schedule](https://nodejs.org/en/about/releases/)), and the latest
release of [Go](https://go.dev/). It may be a good idea to update these
after a Taskcluster release, to get some time with the update in
development environments before deploying new versions.

# Updating Node.js and Go

The easiest path is to run one of the dedicated upgrade commands from the
repository root:

```shell
pnpm upgrade:node
pnpm upgrade:go
```

By default, `pnpm upgrade:node` fetches the latest Node.js LTS release, uses
`nvm` to install it, and installs the pnpm version pinned in `.pnpm-version`.
`pnpm upgrade:go` fetches the latest stable Go
release, uses `gvm` to install it, and updates the pinned `golangci-lint`
version when the Go version changes. Both scripts add a changelog snippet for
the version bump.

Release tasks download pinned Go, Rust, Node.js, and uv archives and verify
their sha256. After any of those versions changes (by script or by hand), run
`pnpm generate`: it updates `taskcluster/toolchain-sha256.yml`, fetching the
official checksum for any new version and dropping stale entries. For a Rust or
uv bump, edit the version (`clients/client-rust/rust-toolchain.toml` or
`.uv-version`), then run `pnpm generate`. Release task generation (and the
`taskgraph-security` CI check) fails until the table is up to date.

These commands require `nvm` and `gvm` to be installed locally. The shell
wrappers load those tools, switch to the target runtime version, and then
delegate the repository updates to `infrastructure/tooling`.

To see the resolved versions and commands without changing the worktree or
installing tools:

```shell
pnpm upgrade:node --dry-run
pnpm upgrade:go --dry-run
```

To pin versions manually, pass explicit `major.minor.patch` versions. Node
versions may include a leading `v`; Go versions may include or omit the `go`
prefix:

```shell
pnpm upgrade:node --node 24.15.0
pnpm upgrade:go --go go1.26.2 --golangci-lint 2.11.2
```

`pnpm upgrade:node` accepts these version selectors:

```shell
pnpm upgrade:node --node latest
pnpm upgrade:node --node 24.15.0
```

`pnpm upgrade:go` accepts these version selectors:

```shell
pnpm upgrade:go --go latest
pnpm upgrade:go --go go1.26.2
pnpm upgrade:go --go 1.26.2
```

The `--golangci-lint` option controls only the pinned version in
`.golangci-lint-version`; the script does not download a `golangci-lint`
binary. In `auto` mode, the pin is updated to the latest release when Go
changes and left alone otherwise.

```shell
pnpm upgrade:go --golangci-lint auto
pnpm upgrade:go --golangci-lint latest
pnpm upgrade:go --golangci-lint skip
pnpm upgrade:go --golangci-lint 2.11.2
```

If the working tree is dirty, the scripts ask before continuing. Pass `--yes`
to skip that prompt, for example when rerunning a partially completed upgrade.

# Updating node manually

Dependabot will open PRs for Node.js, but these will often fail since
additional steps are needed.

To update the node version:

* Install the new node version, such as `nvm install --lts`
* [Install pnpm](development-process.md#node) for the new Node.js version.
* Update `package.json`
* Run `pnpm generate`
* Run `pnpm install`
* Run `pnpm generate`
* Create a changelog file and commit
* Build and push new images (see below)

# Updating pnpm

Set the exact version in `.pnpm-version` and run `pnpm generate`
from the repository root. This updates the root and UI `packageManager`
fields and lockfiles, along with the install commands in CI, release tasks,
Cloud Build and the UI Dockerfile. The root Dockerfile reads `.pnpm-version` directly.

# Updating go manually

To update the go version:

* Install the new go version: `gvm install go1.27.5`
* Use the new go version (--default to set permanently): `gvm use go1.27.5`
* Download modules with `go mod download`
* Update `.go-version`
* Run `pnpm generate`. Some `go` errors may occur, for example on major version updates.
* Run `go mod tidy`
* Run `go fmt ./...`
* Run `go tool goimports -w .`
* Run `pnpm generate` again, should finish cleanly.
* Create a changelog file and commit
* Build and push new images (see below)

# Updating golangci-lint manually

If the Go upgrade requires a newer `golangci-lint`, update
`.golangci-lint-version`. CI uses this file to download the matching
`golangci-lint` release.

# Test
* Push the branch that updates Node.js and/or Go to GitHub, open a PR, and see
  if the tests pass.
