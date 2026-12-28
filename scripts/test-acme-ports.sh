#!/usr/bin/env bash
# Mock socket state and prompts. Never install or request a certificate.
set -euo pipefail
# Bash 3.2 on macOS can read an empty script from process substitution.
installer=$(mktemp)
trap 'rm -f "$installer"' EXIT
sed '/^main "\$@"$/d' install.sh > "$installer"
source "$installer"
has_tty() { return 1; }
ss() {
  case "$2" in
    'sport = :80') printf '%s' "$http" ;;
    'sport = :443') printf '%s' "$tls" ;;
    *) return 1 ;;
  esac
}
http='' tls=''
select_acme_port
[[ $ACME_PORT == 80 ]]
http=nginx
select_acme_port
[[ $ACME_PORT == 443 ]]
tls=nginx
if output=$(select_acme_port 2>&1); then exit 1; fi
grep -qx SG_ACME_PORTS_BUSY <<<"$output"
has_tty() { return 0; }
ask() { echo y; }
interactive_setup() { [[ $CERT_MODE == dns && -z $DOMAIN && $ACME_PORT == 0 ]]; }
DOMAIN=203.0.113.1
select_acme_port
[[ $CERT_MODE == dns && -z $DOMAIN && $ACME_PORT == 0 ]]
