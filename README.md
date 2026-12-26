<p align="center">
  <img src="web/public/brand/singgate.svg" width="88" height="88" alt="SingGate" />
</p>

<h1 align="center">SingGate</h1>

<p align="center"><b>中文</b> · <a href="README.en.md">English</a></p>

<p align="center">基于 sing-box 的代理与 VPN 网关管理面板</p>

<p align="center">
  <img alt="Platform: Linux" src="https://img.shields.io/badge/platform-Ubuntu%20%7C%20Debian%20%7C%20Rocky%20%7C%20Alma%20%7C%20Fedora%20%7C%20CentOS-blue" />
  <img alt="Init: systemd" src="https://img.shields.io/badge/init-systemd-blue" />
  <img alt="Source: v0.47" src="https://img.shields.io/badge/source-v0.47-1d6fe0" />
  <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green" />
</p>

## 一键安装

在使用 systemd 的 Linux 服务器上，以 root 身份运行：

```bash
curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install.sh | bash
```

[最新版本](https://github.com/ClashGate/SingGate/releases/latest) · [手动安装](INSTALL.md)

## 主要功能

- 支持公网 IP、域名、Cloudflare 和自备 HTTPS 证书。
- 管理入站节点、服务端出站、外部订阅和分流规则。
- 通过链接或二维码订阅 sing-box 和 Clash 配置。
- 支持 Tailscale 组网、远程部署和集群节点共享。
- 查看实时流量，备份配置，在线更新面板和内核。

## 常用命令

| 命令 | 用途 |
| --- | --- |
| `singgate` | 打开管理菜单 |
| `singgate status` | 查看运行状态 |
| `singgate sub` | 查看订阅链接 |
| `singgate update` | 更新面板和内核 |

## 致谢

[sing-box](https://github.com/SagerNet/sing-box) · [ACL4SSR](https://github.com/ACL4SSR/ACL4SSR) · [Tower](https://github.com/pengchujin/tower) · [sing-box-dashboard](https://github.com/SagerNet/sing-box-dashboard) · [React](https://react.dev/) · [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) · [Lucide](https://github.com/lucide-icons/lucide)

## 许可

仅供网络与自动化技术学习研究，请遵守所在地法律。MIT License.
