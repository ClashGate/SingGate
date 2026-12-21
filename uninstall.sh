#!/usr/bin/env bash
# SingboxGate one-click uninstaller (firewall rules are never modified)
set -Eeuo pipefail

if [[ -x /usr/local/bin/singboxgate ]]; then
  exec /usr/local/bin/singboxgate uninstall "$@"
elif [[ -x /etc/singboxgate/bin/singboxgate ]]; then
  exec /etc/singboxgate/bin/singboxgate uninstall "$@"
else
  echo "SingboxGate is not installed."
fi
