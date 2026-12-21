#!/usr/bin/env bash
# From the repository root after building web/dist. No publishing.
set -euo pipefail
test -s web/dist/index.html
mkdir -p dist
tmp=$(mktemp -d)
trap 'rm -f "$tmp/singgate"; rmdir "$tmp"' EXIT
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$tmp/singgate" ./cmd/singgate
  tar -czf "dist/singgate-linux-$arch.tar.gz" -C "$tmp" singgate
done
