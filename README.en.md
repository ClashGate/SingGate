<p align="center">
  <img src="web/public/brand/singgate.svg" width="88" height="88" alt="SingGate" />
</p>

<h1 align="center">SingGate</h1>

<p align="center"><a href="README.md">中文</a> · <b>English</b></p>

<p align="center">SingGate · Security-first sing-box proxy and VPN gateway control panel</p>

<p align="center">
  <img alt="Platform: Linux" src="https://img.shields.io/badge/platform-Ubuntu%20%7C%20Debian%20%7C%20Rocky%20%7C%20Alma%20%7C%20Fedora%20%7C%20CentOS-blue" />
  <img alt="Init: systemd" src="https://img.shields.io/badge/init-systemd-blue" />
  <img alt="Source: v0.43" src="https://img.shields.io/badge/source-v0.43-1d6fe0" />
  <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green" />
</p>

## What it does

- **One command to a security-first gateway**: deploy the latest sing-box core and HTTPS web panel on a Linux VPS with strict certificate verification, strong authentication, and ready-to-use client subscriptions.
- **Five ways to get the HTTPS certificate**: powered by sing-box native certificate providers — **IP certificate** (default, no domain or Cloudflare needed, auto-renewed short-lived Let's Encrypt cert), **port mode** (HTTP-01 on port 80), **Cloudflare DNS** (no port 80 needed, supports wildcards), **Cloudflare Origin CA** (15-year ECC origin certificate for CDN setups), or **manual certificate**. Certificate changes preserve nodes; changing the server address replaces all nodes with one fresh default node and rotates subscriptions while keeping the panel password and port intact.
- **Full-featured protocols**: Hysteria2 (with Salamander / Gecko obfuscation, BBR profiles, and HTTP/3 masquerade), TUIC, AnyTLS, NaiveProxy, Snell v6, ShadowTLS v3 (with internal loopback Shadowsocks `aes-256-gcm` detour), VMess + TLS + HTTPUpgrade (CDN-capable), classic Shadowsocks (`aes-256-gcm`), and Mixed (HTTP / SOCKS5). Local and cluster nodes display **sing-box / Clash** compatibility tags, with a one-click **Refresh nodes** action to sync cluster nodes and re-check compatibility.
- **Draft -> Apply**: edits to nodes, outbounds and routing stay in draft until you click Apply, which runs `sing-box check` and reloads atomically so unapplied credentials never leak.
- **Dual client subscriptions (sing-box + Clash)**: switch directly on Home between **sing-box** (`singbox.json` with native TUN stack, optimistic DNS cache, and locally hosted `.srs` rule sets) and **Clash / Mihomo** (single-file ACL4SSR `clash.yaml` that automatically filters out Clash-incompatible nodes such as NaiveProxy and Hysteria2 Gecko), complete with QR codes for one-tap import.
- **Server routing**: new installations and Restore routing defaults provide six groups starting on direct, with drag-and-drop ordering and live outbound switching in Dashboard. Enter one public HTTPS `.srs` URL per line; saving downloads them locally for core use after apply.
- **Server outbounds**: import common share links, sing-box JSON and HTTPS subscriptions, then copy each imported node as a standard share link. NaiveProxy uses the community-compatible `naive+https://` format.
- **Multi-member cluster**: enter another SingGate or ClashGate panel's HTTPS address and password under **Add an existing panel** for bidirectional encrypted peering, quick sign-in, server exits, compatible node imports (with sing-box / Clash badges), and same-project config sync.
- **Maintenance & remote control**: one-click panel and sing-box updates, optional weekly auto-updates, **official sing-box client remote control** (`/singbox-api` with dedicated Bearer key), portable **backup & restore**, opt-in **MCP API**, custom server editor (with JSON formatting and `sing-box schema` download), and the official **sing-box-dashboard** from Home.
- **Single binary, bilingual, three themes**: Go + React embedded binary with Light / Dark / Liquid Glass themes and Chinese / English localization.

## Install

Run as root in Bash on your Linux VPS. Installs the latest stable Release.

```bash
curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install-latest.sh | bash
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

New installations use stable panel releases. Both stable and test channels use the latest sing-box preview core so all capabilities stay consistent. Confirming a channel switch in **Settings → Update channel** updates and briefly restarts the panel.

Starting with 0.33, stable and test builds share a numeric version sequence.

| Command | Description |
| --- | --- |
| `singgate switch-channel test` / `singgate switch-channel stable` | Switch panel channel immediately |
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
- `acme/`: HTTPS certificates managed by sing-box ACME / Origin CA
- `certs/`: `fullchain.pem` and `privkey.pem` for manual certificate mode
- `client/`: local `singbox.json` and `clash.yaml` client backups

## Acknowledgements

- [sing-box](https://github.com/SagerNet/sing-box) — proxy core and built-in ACME
- [ACL4SSR](https://github.com/ACL4SSR/ACL4SSR) — ACL4SSR routing rules and naming
- [Tower](https://github.com/pengchujin/tower) — converted ACL4SSR sing-box `.srs` rule sets
- [sing-box-dashboard](https://github.com/SagerNet/sing-box-dashboard) — runtime dashboard
- [React](https://react.dev/) — panel UI
- [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) — styling
- [Lucide](https://github.com/lucide-icons/lucide) — icons

## License

For learning and research on networking and automation. Obey local law. MIT License.
