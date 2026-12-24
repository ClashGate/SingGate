#!/usr/bin/env bash
# From the repository root after building web/dist. No publishing.
set -euo pipefail
test -s web/dist/index.html
out=${OUT_DIR:-dist}
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -f "$tmp/singgate"; rmdir "$tmp"' EXIT
channel=${SG_CHANNEL:-stable}
[[ "$channel" == stable || "$channel" == test ]]
ldflags="-X github.com/ClashGate/SingGate/internal/version.ReleaseChannel=$channel"
if [[ -n "${SG_TAG:-}" ]]; then
  running="${SG_TAG#v}"
  ldflags+=" -X github.com/ClashGate/SingGate/internal/version.Running=$running"
fi
flags=(-ldflags "$ldflags")
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build "${flags[@]}" -buildvcs=false -trimpath -o "$tmp/singgate" ./cmd/singgate
  tar -czf "$out/singgate-linux-$arch.tar.gz" -C "$tmp" singgate -C "$PWD" install.sh scripts/init/singgate{,-core}.service
done
