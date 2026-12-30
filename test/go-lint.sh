#!/bin/bash

set -e

# goimports also applies gofmt formatting, so this covers gofmt too.
echo "Running goimports.."
unformatted_files=$(git ls-files | grep '\.go$' | xargs go tool goimports -l)
if [ -n "${unformatted_files}" ]; then
    echo 'Go files not formatted with goimports (fix with `go tool goimports -w <file>`):'
    echo "${unformatted_files}"
    exit 1;
fi

echo "Running go mod tidy -diff.."
if ! go mod tidy -diff; then
    echo 'go.mod/go.sum are not tidy (fix with `go mod tidy`)'
    exit 1;
fi

# golangci-lint checks one GOOS at a time, so lint each OS and engine that
# generic-worker supports (from .platforms.yml); the other Go code is covered
# along the way. No package uses cgo, so linting another OS from this host
# checks the same code as linting on it.
platforms="$(GOOS="" GOARCH="" go run github.com/taskcluster/taskcluster/v120/internal/platforms generic-worker)"
for target in $(cut -d/ -f1,2 <<< "${platforms}" | sort -u); do
  engine="${target%/*}"
  goos="${target#*/}"
  echo "Running golangci-lint for ${goos} (${engine} engine).."
  GOOS="${goos}" golangci-lint run --build-tags "${engine}" --timeout=5m
done
