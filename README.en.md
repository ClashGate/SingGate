# SingboxGate

![Version](https://img.shields.io/badge/version-v0.03-111318)
![License](https://img.shields.io/badge/license-MIT-4b5563)

[中文](README.md)

A one-click **sing-box** proxy server and HTTPS web panel for beginners.

## One-click install

```bash
curl -fsSL https://raw.githubusercontent.com/SingboxGate/SingboxGate/main/install.sh | bash
```

## Features (v0.03)

- **HTTPS certificate management**: powered by sing-box native ACME (`certificate_providers`), supporting IP certificates (default), port HTTP-01, Cloudflare DNS-01, and manual certificates; switch modes, change domains/IPs, update Cloudflare API Tokens without re-issuance, and inspect failure reasons directly in the panel.
- **Protocols**: Hysteria2, TUIC, AnyTLS, NaiveProxy, Snell v6, ShadowTLS v3 (with internal loopback Shadowsocks `aes-256-gcm` detour), VMess + TLS + WS (CDN-capable), and Mixed (HTTP / SOCKS5); fresh installs create 1 Hysteria2 node by default.
- **Draft -> Apply**: edits are staged as drafts and applied atomically after `sing-box check`; unapplied credentials never leak to subscriptions.
- **Native subscription**: serves `singbox.json` (sing-box 1.14+ format) with QR code, plus per-node share links, outbound JSON, and QR codes.
- **Low-maintenance**: check for updates and upgrade from the panel, update the sing-box core in one click, optional weekly auto update.
- **Web panel**: single Go binary with embedded React UI, Light / Dark skins, and Chinese / English localization.

## Commands

| Command | Description |
| --- | --- |
| `singboxgate` | Open interactive menu |
| `singboxgate status` | Show core, panel, certificate, and port status |
| `singboxgate info` | Show live node links and panel address |
| `singboxgate sub` | Show subscription URL |
| `singboxgate reset-sub` | Rotate subscription URL immediately |
| `singboxgate reset-password` | Reset panel password to a random value |
| `singboxgate restart` | Validate config and restart sing-box |
| `singboxgate log` | Show recent service logs |
| `singboxgate cert [domain]` | Switch certificate mode or change domain / IP |
| `singboxgate update` | Update sing-box core and panel |
| `singboxgate lang [zh\|en]` | Switch CLI language |
| `singboxgate uninstall` | Uninstall (firewall rules untouched) |
