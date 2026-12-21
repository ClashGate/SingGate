#!/usr/bin/env bash
# SingGate one-click uninstaller (firewall rules are never modified)
set -Eeuo pipefail

if [[ -x /usr/local/bin/singgate ]]; then
  exec /usr/local/bin/singgate uninstall "$@"
elif [[ -x /etc/singgate/bin/singgate ]]; then
  exec /etc/singgate/bin/singgate uninstall "$@"
else
  echo "SingGate is not installed."
fi
