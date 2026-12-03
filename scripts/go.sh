#!/usr/bin/env bash
# scripts/go.sh <go args...> — runs the go tool in a golang:1.27 container
# (Go is not installed on the host). Example: scripts/go.sh test ./...
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p "$HOME/.cache/laravel-go-mod" "$HOME/.cache/laravel-go-build"
podman run --rm -v "$PWD":/src:Z -v "$HOME/.cache/laravel-go-mod":/go/pkg/mod:Z \
  -v "$HOME/.cache/laravel-go-build":/root/.cache/go-build:Z -w /src -e CGO_ENABLED=0 -e GOFLAGS=-mod=mod \
  docker.io/library/golang:1.27 go "$@"
