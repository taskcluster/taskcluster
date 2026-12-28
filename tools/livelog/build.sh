#!/bin/bash

set -e

outdir="./"

if ! test -z "$1"; then
    outdir=$1
fi

build() {
    local output=livelog-${1}-${2}
    GOOS="${1}" GOARCH="${2}" CGO_ENABLED=0 go build -o $outdir/$output .
    echo $output
}

echo "Building livelog:"
# separate assignment, so that `set -e` stops the build if this fails
platforms="$(GOOS="" GOARCH="" go run github.com/taskcluster/taskcluster/v120/internal/platforms go-binaries)"
for platform in ${platforms}; do
    build "${platform%/*}" "${platform#*/}"
done
