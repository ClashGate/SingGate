<p align="center">
  <img src="web/public/brand/singgate.svg" width="88" height="88" alt="SingGate" />
</p>

<h1 align="center">SingGate</h1>

<p align="center"><a href="README.md">中文</a> · <b>English</b></p>

<p align="center">SingGate · a simple, safe proxy server on the sing-box core</p>

<p align="center">
  <img alt="Platform: Linux" src="https://img.shields.io/badge/platform-Ubuntu%20%7C%20Debian%20%7C%20Rocky%20%7C%20Alma%20%7C%20Fedora%20%7C%20CentOS-blue" />
  <img alt="Init: systemd" src="https://img.shields.io/badge/init-systemd-blue" />
  <img alt="Source: v0.34" src="https://img.shields.io/badge/source-v0.34-1d6fe0" />
  <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green" />
</p>

## What it does

- **One command to a working server**: deploy a sing-box (1.14+) proxy server and HTTPS web panel on a common Linux VPS; the installer prints a ready-to-use subscription URL.
- **Four ways to get the HTTPS certificate**: powered by sing-box native ACME — **IP certificate** (default, no domain or Cloudflare needed, auto-renewed short-lived Let's Encrypt cert), **port mode** (HTTP-01 on port 80), **Cloudflare DNS** (no port 80 needed, supports wildcards), or **manual certificate**. Certificate changes preserve nodes. Changing the server address replaces all nodes with one new default node and rotates the subscription link while preserving the panel password and port.
- **Multiple protocols**: Hysteria2 (1 default node on fresh install), TUIC, AnyTLS, NaiveProxy, Snell v6, ShadowTLS v3 (with internal loopback Shadowsocks `aes-256-gcm` detour), VMess + TLS + HTTPUpgrade (CDN-capable), classic Shadowsocks (`aes-256-gcm`), and Mixed (HTTP / SOCKS5), added or rotated in a few clicks.
- **Draft -> Apply**: edits to nodes, outbounds and routing stay in draft until you click Apply, which runs `sing-box check` and reloads atomically so unapplied credentials never leak.
- **Native subscription**: serves a sing-box 1.14+ `singbox.json` subscription with an ACL4SSR-style profile. Common `.srs` files are bundled in SingGate and served from stable local URLs instead of external GitHub links. The QR code opens iOS sing-box with the profile name and URL already filled in.
- **Server routing** — New installations and Restore routing defaults provide six groups that start on direct. Use Dashboard to select block or an available exit. Enter one public HTTPS .srs URL per line. Saving the draft downloads the files for local use after apply. Client subscriptions retain the fixed ACL4SSR template.
- **Server outbounds**: import common share links, sing-box JSON and HTTPS subscriptions, then copy each imported node as a standard share link. Importable local nodes can also be copied from the Server outbounds page for use on another server. NaiveProxy uses the community-compatible `naive+https://` format.
- **Multi-member cluster** — Enter another SingGate or ClashGate panel’s HTTPS address and password under **Add an existing panel**. Both panels gain server exits and quick sign-in. Set the local panel name, import compatible nodes, or sync configuration within the same project.
- **Low maintenance**: check for updates and upgrade in one click, update the sing-box core from the panel, turn on weekly auto-updates, export/restore portable **backups**, toggle the opt-in **MCP API**, and open the official **sing-box-dashboard** runtime dashboard from Home.
- **Clean single binary**: Go + React embedded binary with Light / Dark themes and Chinese / English localization.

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

New installations use stable releases. Confirm a switch in **Settings → Update channel** to update and briefly restart both components. Test builds pair a published prerelease from `test` with an official sing-box prerelease. Returning to stable allows downgrades. If the new core rejects the current configuration, the switch stops.

Starting with 0.33, stable and test builds share a numeric version sequence. Older updaters cannot discover numeric test releases. Use a verified test archive for the first migration.

| Command | Description |
| --- | --- |
| `singgate switch-channel test` / `singgate switch-channel stable` | Switch both components immediately |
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
- [ACL4SSR](https://github.com/ACL4SSR/ACL4SSR) — ACL4SSR routing rules and naming
- [Tower](https://github.com/pengchujin/tower) — converted ACL4SSR sing-box `.srs` rule sets
- [sing-box-dashboard](https://github.com/SagerNet/sing-box-dashboard) — runtime dashboard
- [React](https://react.dev/) — panel UI
- [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) — styling
- [Lucide](https://github.com/lucide-icons/lucide) — icons

## License

For learning and research on networking and automation. Obey local law. MIT License.
