# <img src="web/public/brand/singgate-mark.png" width="64" height="64" align="middle" alt=""> SingGate

![Version](https://img.shields.io/badge/version-v0.13-111318)
![License](https://img.shields.io/badge/license-MIT-4b5563)

[中文](README.md)

A one-click **sing-box** proxy server and HTTPS web panel for beginners.

## One-click install

Works on common Linux VPS distros (Ubuntu / Debian / Rocky / Alma / Fedora / CentOS; requires `root` and `systemd`):

```bash
curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install.sh | bash
```

> For manual checksum verification or local-binary installation, see [INSTALL.md](INSTALL.md) (latest release archives: [Releases](https://github.com/ClashGate/SingGate/releases/latest)).
>
> One-click uninstall (firewall rules untouched): `curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/uninstall.sh | bash`

## Features (v0.13)

- **Multi-member cluster administration** — On `/cluster`, manually pair multiple existing public HTTPS panels (up to 32), check health per member, **quick-open member panels via one-time SSO**, trigger **remote member upgrades**, sync **shared cluster inbound & `<host>|Cluster` server routing exits** (direct exit, no multi-hop loops), **sync portable inbounds/outbounds/routing configs to members**, and run **SSH one-click remote VPS deployment** (TOFU host-key verification).
- **Member nodes & subscription import** — Grant or revoke local node inventory sharing per member, manually refresh live member nodes and share links, copy links, and add/remove member nodes directly in your local `singbox.json` client subscription (auto-pruned when a member leaves).
- **Under construction** — Backup and restore are unavailable.
- **Custom server mode disabled** — Existing custom installations can restore their saved defaults from /advanced. Enabling and editing are disabled.
- **Routing** — Build ordered server and subscription groups from domain suffixes, exact domains and IP prefixes. Choose preferred outbounds and a fallback, then save and apply. Client-only edits take effect on subscription refresh without a server reload.
- **Server outbounds and converter** — Paste native JSON or basic share links, load a file, or add a public HTTPS subscription. Refresh manually, review the draft and apply. Server routing defaults to direct. See [supported formats and limits](handoff/README.md#39-server-outbounds-and-conversion).
- **HTTPS certificate management**: powered by sing-box native ACME (`certificate_providers`), supporting IP certificates (default), port HTTP-01, Cloudflare DNS-01, and manual certificates; switch modes, change domains/IPs, update Cloudflare API Tokens without re-issuance, and inspect failure reasons directly in the panel.
- **Protocols**: Hysteria2, TUIC, AnyTLS, NaiveProxy, Snell v6, ShadowTLS v3 (with internal loopback Shadowsocks `aes-256-gcm` detour), VMess + TLS + WS (CDN-capable), and Mixed (HTTP / SOCKS5); fresh installs create 1 Hysteria2 node by default.
- **Draft -> Apply**: edits are staged as drafts and applied atomically after `sing-box check`; unapplied credentials never leak to subscriptions.
- **Native subscription**: serves `singbox.json` (sing-box 1.14+ format) with QR code, plus per-node share links, outbound JSON, and QR codes.
- **Low-maintenance**: check for updates and upgrade from the panel, update the sing-box core in one click, optional weekly auto update.
- **Web panel**: single Go binary with embedded React UI, Light / Dark skins, and Chinese / English localization.

## Commands

| Command | Description |
| --- | --- |
| `singgate` | Open interactive menu |
| `singgate status` | Show core, panel, certificate, and port status |
| `singgate info` | Show live node links and panel address |
| `singgate sub` | Show subscription URL |
| `singgate reset-sub` | Rotate subscription URL immediately |
| `singgate reset-password` | Reset panel password to a random value |
| `singgate restart` | Validate config and restart sing-box |
| `singgate log` | Show recent service logs |
| `singgate cert [domain]` | Switch certificate mode or change domain / IP |
| `singgate update` | Update sing-box core and panel |
| `singgate lang [zh\|en]` | Switch CLI language |
| `singgate uninstall` | Uninstall (firewall rules untouched) |
