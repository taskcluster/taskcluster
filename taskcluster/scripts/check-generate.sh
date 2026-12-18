#!/usr/bin/env bash
set -eu

# Generators print entire files. Replay them only when the check fails.
log=$(mktemp)
trap 'rm -f "$log"' EXIT
trap 'cat "$log"' ERR

echo "Running pnpm generate"
corepack pnpm generate >"$log" 2>&1
output=$(git status --porcelain)
if [ -n "$output" ]; then
  cat "$log"
  echo "*** pnpm generate produced changes to the repository; these changes should be checked in ***"
  echo "$output"
  git --no-pager diff
  exit 1
fi
