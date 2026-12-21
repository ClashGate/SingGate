#!/usr/bin/env bash
# Stable entry point. Install the latest published release, never the development build.
set -euo pipefail

repo=ClashGate/SingGate
latest=$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest")
if [[ ! $latest =~ ^https://github\.com/ClashGate/SingGate/releases/tag/v[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]; then
  printf '%s\n' 'Could not resolve the latest SingGate release.' >&2
  exit 1
fi

installer=$(mktemp)
trap 'rm -f "$installer"' EXIT
curl -fsSL "https://raw.githubusercontent.com/$repo/${latest##*/}/install.sh" -o "$installer"
bash "$installer" "$@"
