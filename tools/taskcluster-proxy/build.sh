#!/bin/bash

set -e

outdir="./"

if ! test -z "$1"; then
  outdir=$1
fi

build() {
  local output=taskcluster-proxy-${1}-${2}
  GOOS="${1}" GOARCH="${2}" CGO_ENABLED=0 go build -ldflags "-X main.revision=$(git rev-parse HEAD)" -o $outdir/$output .
  echo $output
}

echo "Building tc-proxy:"
# separate assignment, so that `set -e` stops the build if this fails
platforms="$(GOOS="" GOARCH="" go run github.com/taskcluster/taskcluster/v120/internal/platforms go-binaries)"
for platform in ${platforms}; do
  build "${platform%/*}" "${platform#*/}"
done
