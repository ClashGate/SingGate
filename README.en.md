<p align="center">
  <img src="web/public/brand/singgate.svg" width="88" height="88" alt="SingGate" />
</p>

<h1 align="center">SingGate</h1>

<p align="center"><a href="README.md">中文</a> · <b>English</b></p>

<p align="center">A sing-box control panel for proxy servers and VPN gateways</p>

<p align="center">
  <img alt="Platform: Linux" src="https://img.shields.io/badge/platform-Ubuntu%20%7C%20Debian%20%7C%20Rocky%20%7C%20Alma%20%7C%20Fedora%20%7C%20CentOS-blue" />
  <img alt="Init: systemd" src="https://img.shields.io/badge/init-systemd-blue" />
  <img alt="Source: v0.47" src="https://img.shields.io/badge/source-v0.47-1d6fe0" />
  <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green" />
</p>

## Install

Run as root on a Linux server with systemd.

```bash
curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install.sh | bash
```

[Latest release](https://github.com/ClashGate/SingGate/releases/latest) · [Manual installation](INSTALL.md)

## Features

- Set up HTTPS using a public IP, a domain, Cloudflare or your own certificate.
- Manage inbound nodes, outbounds, subscriptions and routing rules.
- Subscribe with sing-box or Clash using a link or QR code.
- Connect servers with Tailscale, deploy remote panels and share cluster nodes.
- Monitor traffic, back up settings and update the panel and core.

## Commands

| Command | Action |
| --- | --- |
| `singgate` | Open the menu |
| `singgate status` | Check service status |
| `singgate sub` | Show subscription links |
| `singgate update` | Update the panel and core |

## Acknowledgements

[sing-box](https://github.com/SagerNet/sing-box) · [ACL4SSR](https://github.com/ACL4SSR/ACL4SSR) · [Tower](https://github.com/pengchujin/tower) · [sing-box-dashboard](https://github.com/SagerNet/sing-box-dashboard) · [React](https://react.dev/) · [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) · [Lucide](https://github.com/lucide-icons/lucide)

## License

For learning and research on networking and automation. Obey local law. MIT License.
