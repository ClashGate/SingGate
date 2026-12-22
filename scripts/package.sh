#!/usr/bin/env bash
# From the repository root after building web/dist. No publishing.
set -euo pipefail
test -s web/dist/index.html
out=${OUT_DIR:-dist}
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -f "$tmp/singgate"; rmdir "$tmp"' EXIT
flags=()
if [[ -n ${SG_TEST_VERSION:-} ]]; then
  [[ "$SG_TEST_VERSION" =~ ^[0-9]+\.[0-9]{2,}-test\.[1-9][0-9]*$ ]]
  flags=(-ldflags "-X github.com/ClashGate/SingGate/internal/version.Running=$SG_TEST_VERSION")
fi
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build "${flags[@]}" -buildvcs=false -trimpath -o "$tmp/singgate" ./cmd/singgate
  tar -czf "$out/singgate-linux-$arch.tar.gz" -C "$tmp" singgate -C "$PWD" install.sh scripts/init/singgate{,-core}.service
done
