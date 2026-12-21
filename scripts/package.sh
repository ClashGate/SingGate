#!/usr/bin/env bash
# From the repository root after building web/dist. No publishing.
set -euo pipefail
test -s web/dist/index.html
out=${OUT_DIR:-dist}
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -f "$tmp/singgate"; rmdir "$tmp"' EXIT
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -buildvcs=false -trimpath -o "$tmp/singgate" ./cmd/singgate
  tar -czf "$out/singgate-linux-$arch.tar.gz" -C "$tmp" singgate -C "$PWD" install.sh scripts/init/singgate{,-core}.service
done
