#!/usr/bin/env bash
# Build darwin/amd64 binaries that run on macOS 10.15 Catalina, named
# <tool>-darwin-amd64-catalina, into the given directory.
#
# Stock Go 1.25+ binaries abort at load on macOS < 12: crypto/x509 imports
# SecTrustCopyCertificateChain (macOS 12+) and dyld binds it eagerly.
# go-catalina.patch restores the Go 1.24 code, which reads the verified chain
# with SecTrustGetCertificateCount/SecTrustGetCertificateAtIndex instead (both
# still exported by current macOS). We build that patched toolchain from the
# source in the stock GOROOT, using the stock toolchain as bootstrap.
#
# Usage: build.sh <output directory> [toolchain directory]
# The patched toolchain is built in a temporary directory and removed
# afterwards, unless a (new) toolchain directory is given to keep it in.
set -euo pipefail

out="$(mkdir -p "${1:?usage: build.sh <output directory>}" && cd "$1" && pwd)"
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../../../.." && pwd)"
stock="$(go env GOROOT)"
revision="$(git -C "$root" rev-parse HEAD)"

if [ -n "${2:-}" ]; then
  goroot="$2"
else
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  goroot="$tmp/go"
fi

echo "Building patched $(go env GOVERSION) toolchain for Catalina"
cp -R "$stock" "$goroot"
chmod -R u+w "$goroot"
if ! (cd "$goroot" && patch -p1 --forward --batch < "$here/go-catalina.patch"); then
  echo "go-catalina.patch does not apply to $(go env GOVERSION); update it for the new Go release" >&2
  exit 1
fi
(cd "$goroot/src" && env -u GOROOT -u GOFLAGS GOROOT_BOOTSTRAP="$stock" bash make.bash)

GOROOT="$(cd "$goroot" && pwd)"
export GOROOT GOTOOLCHAIN=local GOOS=darwin GOARCH=amd64 CGO_ENABLED=0
go="$GOROOT/bin/go"

build() {
  local name="$1" dir="$2" tags="$3" ldflags="$4"
  local bin="$out/$name-darwin-amd64-catalina"
  (cd "$root/$dir" && "$go" build -tags "$tags" -ldflags "$ldflags" -o "$bin" .)
  # Fail if the binary imports a system symbol not known to exist on 10.15
  # (see macos-10.15-imports.txt), such as SecTrustCopyCertificateChain.
  local syms unknown
  syms="$("$go" tool nm "$bin")"
  unknown="$(awk '$(NF-1) == "U" { print $NF }' <<<"$syms" | sort -u | comm -23 - <(grep -v '^#' "$here/macos-10.15-imports.txt" | sort -u))"
  if [ -n "$unknown" ]; then
    echo "$bin imports symbols not known to exist on macOS 10.15:" >&2
    echo "$unknown" >&2
    exit 1
  fi
  basename "$bin"
}

build generic-worker-multiuser workers/generic-worker multiuser "-X main.revision=$revision"
build generic-worker-insecure workers/generic-worker insecure "-X main.revision=$revision"
build start-worker tools/worker-runner/cmd/start-worker "" ""
build livelog tools/livelog "" ""
build taskcluster-proxy tools/taskcluster-proxy "" "-X main.revision=$revision"
