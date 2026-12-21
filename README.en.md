<p align="center">
  <img src="web/public/brand/singgate-mark.png" width="88" height="88" alt="SingGate" />
</p>

<h1 align="center">SingGate</h1>

<p align="center"><a href="README.md">中文</a> · <b>English</b></p>

<p align="center">SingGate · a simple, safe proxy server on the sing-box core</p>

<p align="center">
  <img alt="Platform: Linux" src="https://img.shields.io/badge/platform-Ubuntu%20%7C%20Debian%20%7C%20Rocky%20%7C%20Alma%20%7C%20Fedora%20%7C%20CentOS-blue" />
  <img alt="Init: systemd" src="https://img.shields.io/badge/init-systemd-blue" />
  <img alt="Source: v0.21" src="https://img.shields.io/badge/source-v0.21-1d6fe0" />
  <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green" />
</p>

## What it does

- **One command to a working server**: deploy a sing-box (1.14+) proxy server and HTTPS web panel on a common Linux VPS; the installer prints a ready-to-use subscription URL.
- **Four ways to get the HTTPS certificate**: powered by sing-box native ACME — **IP certificate** (default, no domain or Cloudflare needed, auto-renewed short-lived Let's Encrypt cert), **port mode** (HTTP-01 on port 80), **Cloudflare DNS** (no port 80 needed, supports wildcards), or **manual certificate**. Switch modes or change domains directly in the panel.
- **Multiple protocols**: Hysteria2 (1 default node on fresh install), TUIC, AnyTLS, NaiveProxy, Snell v6, ShadowTLS v3 (with internal loopback Shadowsocks `aes-256-gcm` detour), VMess + TLS + HTTPUpgrade (CDN-capable), classic Shadowsocks (`aes-256-gcm`), and Mixed (HTTP / SOCKS5), added or rotated in a few clicks.
- **Draft -> Apply**: edits to nodes, outbounds and routing stay in draft until you click Apply, which runs `sing-box check` and reloads atomically so unapplied credentials never leak.
- **Native subscription**: serves sing-box 1.14+ native `singbox.json` subscriptions with QR codes, plus per-node share links, outbound JSON and QR codes.
- **Server and client routing**: route domains and IP prefixes to different exits in the panel; import external outbounds, HTTPS subscriptions and convert node formats.
- **Multi-member cluster**: pair multiple SingGate servers or deploy new ones over SSH; includes one-click SSO panel login, remote upgrades, importing member nodes into your local subscription, shared cluster inbound & `<host>|Cluster` routing exits, and config sync.
- **Low maintenance**: check for updates and upgrade in one click, update the sing-box core from the panel, turn on weekly auto-updates, export/restore portable **backups**, toggle the opt-in **MCP API**, and open the **Zashboard** runtime dashboard from Home.
- **Clean single binary**: Go + React embedded binary with Light / Dark themes and Chinese / English localization.

## Install

Run as root in Bash on your Linux VPS. This resolves the latest stable Release and runs the installer at that tag, not at the development branch.

```bash
url="$(curl -fsSL -o /dev/null -w '%{url_effective}' https://github.com/ClashGate/SingGate/releases/latest)" &&
[[ "$url" =~ ^https://github\.com/ClashGate/SingGate/releases/tag/v[0-9]+\.[0-9]+(\.[0-9]+)?$ ]] &&
(set -o pipefail; curl -fsSL "https://raw.githubusercontent.com/ClashGate/SingGate/${url##*/}/install.sh" | bash)
```

For manual installation, download the archive and checksums from the [latest Release](https://github.com/ClashGate/SingGate/releases/latest) and follow [INSTALL.md](INSTALL.md).

## Commands

Run `singgate` for the interactive menu, or use a subcommand:

### Everyday

| Command | Description |
| --- | --- |
| `singgate status` | Show core, panel, certificate and port status |
| `singgate info` | Show live node links and panel address |
| `singgate log` | Show recent service logs |
| `singgate restart` | Validate config and restart sing-box |

### Subscription and panel

| Command | Description |
| --- | --- |
| `singgate sub` | Show the subscription URL |
| `singgate reset-sub` | Rotate the subscription URL (old link stops at once) |
| `singgate reset-password` | Reset the panel password to a random value |
| `singgate cert [domain]` | Switch certificate mode or change domain / IP |

### Update and maintenance

| Command | Description |
| --- | --- |
| `singgate update` | Update sing-box core and SingGate panel |
| `singgate lang [zh\|en]` | Switch CLI language |
| `singgate help` | List all subcommands |

### Uninstall

| Command | Description |
| --- | --- |
| `singgate uninstall` | Uninstall (firewall rules untouched) |

## Layout

Everything is under `/etc/singgate/`:

- `sing-box`: proxy core binary
- `bin/singgate`: single panel + CLI binary (symlinked to `/usr/local/bin/singgate`)
- `config.json`: compiled server configuration
- `state.json` / `panel.json` / `cluster.json`: panel state, auth and cluster trust records
- `acme/`: HTTPS certificates managed by sing-box ACME
- `certs/`: `fullchain.pem` and `privkey.pem` for manual certificate mode
- `client/`: local `singbox.json` client backup

## Acknowledgements

- [sing-box](https://github.com/SagerNet/sing-box) — proxy core and built-in ACME
- [Zashboard](https://github.com/Zephyruso/zashboard) — runtime dashboard
- [React](https://react.dev/) — panel UI
- [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) — styling
- [Lucide](https://github.com/lucide-icons/lucide) — icons

## License

For learning and research on networking and automation. Obey local law. MIT License.
