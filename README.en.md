# <img src="web/public/brand/singgate-mark.png" width="64" height="64" align="middle" alt=""> SingGate

![Version](https://img.shields.io/badge/version-v0.10-111318)
![License](https://img.shields.io/badge/license-MIT-4b5563)

[中文](README.md)

A one-click **sing-box** proxy server and HTTPS web panel for beginners.

## Linux installation

[Download v0.10](https://github.com/ClashGate/SingGate/releases/tag/v0.10) and follow the [installation guide](INSTALL.md). Requires systemd and network access for sing-box.

## Features (v0.10)

- **Member nodes** — In Cluster administration, explicitly grant or revoke access to local node names, protocols and listener status. New pairs share by default. Existing permissions are preserved. Refresh manually for a snapshot. Open the member login page separately with no credentials attached.
- **Cluster administration** — On /cluster, both administrators enter the other public HTTPS origin. Create a five-minute invitation on one panel and privately transfer it to the other. Check health manually. Remove revokes access locally, while Leave also tries to notify the peer. If interrupted, check both panels and remove any remaining link before retrying. No traffic forwarding or configuration sharing.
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
