# <img src="web/public/brand/singgate-mark.png" width="64" height="64" align="middle" alt=""> SingGate

![Version](https://img.shields.io/badge/version-v0.13-111318)
![License](https://img.shields.io/badge/license-MIT-4b5563)

[English](README.en.md)

面向新手的一键 **sing-box** 代理服务端与 HTTPS Web 管理面板。

## 一键安装

支持常见 Linux VPS（Ubuntu / Debian / Rocky / Alma / Fedora / CentOS，需 `root` 与 `systemd`）：

```bash
curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install.sh | bash
```

> 如需手动校验压缩包或使用本地二进制安装，见 [INSTALL.md](INSTALL.md)（最新公开安装包：[Releases](https://github.com/ClashGate/SingGate/releases/latest)）。
>
> 一键卸载（不修改防火墙规则）：`curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/uninstall.sh | bash`

## 当前功能（v0.13）

- **多成员集群管理**：在 `/cluster` 手动配对多个已有的公网 HTTPS 面板（最多 32 个），支持按成员健康检查、**SSO 免密快捷打开成员面板**、**远程一键升级**、**共享集群入站与 `<host>|Cluster` 分流出站**（防多跳直连）、**一键同步入站/出站/分流配置**，以及 **SSH 一键部署新服务器**（TOFU 主机密钥校验）。
- **成员节点清单与订阅导入**：按成员独立开关本机清单共享，手动刷新获取成员已应用节点与分享链接，支持一键复制或导入/移出本机 `singbox.json` 客户端订阅（成员离开自动清理）。
- **施工中**：备份与恢复暂不可用。
- **自定义服务端已停用**：现有自定义配置保持运行，可从 /advanced 恢复默认配置，无法重新启用或编辑。
- **分流**：为服务端和客户端分别设置有序策略组，支持域名后缀、精确域名及 IP 网段，选择首选出站和未匹配流量的去向。仅修改客户端分流时无需重载服务端，应用后请刷新订阅。
- **服务端出站与节点转换**：支持粘贴原生 JSON、基础分享链接、读取文件或添加公网 HTTPS 订阅。手动刷新后可检查草稿再应用，默认仍为直连。
- **自动 HTTPS 证书与管理**：基于 sing-box 内置 ACME（`certificate_providers`），支持 IP 证书（默认）、端口模式、Cloudflare DNS API 及手动证书；面板支持在线切换证书模式、更换域名 / IP、仅更新 Cloudflare Token（不重签证书）并展示签发失败原因，管理面板每 30 秒自动热加载证书。
- **入站协议**：Hysteria2、TUIC、AnyTLS、NaiveProxy、Snell v6、ShadowTLS v3（内置 Shadowsocks `aes-256-gcm` 回环链路）、VMess + TLS + WS（支持 CDN）、Mixed（HTTP / SOCKS5）；首次安装默认生成 1 个 Hysteria2 节点。
- **草稿 → 应用配置**：新增、删除或重置节点凭证先保存在草稿中，点击「应用配置」统一校验并原子重载，避免中途泄漏未生效凭证。
- **原生订阅**：提供 `singbox.json`（sing-box 1.14+ 格式）订阅链接与二维码，单节点支持分享链接、配置 JSON 与二维码。
- **省心维护**：面板一键检查更新并升级，一键更新 sing-box 内核，可开启每周自动更新。
- **管理面板**：React + Go 单二进制，默认浅色 / 深色双皮肤，中文 / English 双语。

## 常用命令

| 命令 | 说明 |
| --- | --- |
| `singgate` | 打开交互管理菜单 |
| `singgate status` | 查看运行状态、证书与端口 |
| `singgate info` | 查看节点分享链接与面板地址 |
| `singgate sub` | 查看订阅链接 |
| `singgate reset-sub` | 更换订阅链接（旧链接立即失效） |
| `singgate reset-password` | 随机重置面板密码 |
| `singgate restart` | 校验配置并重启 sing-box |
| `singgate log` | 查看最近服务日志 |
| `singgate cert [domain]` | 切换证书模式或更换域名 / IP |
| `singgate update` | 更新 sing-box 内核与面板 |
| `singgate lang [zh\|en]` | 切换命令行语言 |
| `singgate uninstall` | 卸载（不修改防火墙规则） |
