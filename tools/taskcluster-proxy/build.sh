#!/bin/bash

# Builds the release binaries into the given directory (default: this one).
GOOS="" GOARCH="" exec go run ../../internal/goscripts build --out "${1:-.}"
