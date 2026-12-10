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

for engine in multiuser insecure; do
  echo "Running golangci-lint for ${engine} engine.."
  golangci-lint run --build-tags "${engine}" --timeout=5m
done
