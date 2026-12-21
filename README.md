# SingboxGate

![Version](https://img.shields.io/badge/version-v0.03-111318)
![License](https://img.shields.io/badge/license-MIT-4b5563)

[English](README.en.md)

面向新手的一键 **sing-box** 代理服务端与 HTTPS Web 管理面板。

## 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/SingboxGate/SingboxGate/main/install.sh | bash
```

## 当前功能（v0.03）

- **自动 HTTPS 证书与管理**：基于 sing-box 内置 ACME（`certificate_providers`），支持 IP 证书（默认）、端口模式、Cloudflare DNS API 及手动证书；面板支持在线切换证书模式、更换域名 / IP、仅更新 Cloudflare Token（不重签证书）并展示签发失败原因，管理面板每 30 秒自动热加载证书。
- **入站协议**：Hysteria2、TUIC、AnyTLS、NaiveProxy、Snell v6、ShadowTLS v3（内置 Shadowsocks `aes-256-gcm` 回环链路）、VMess + TLS + WS（支持 CDN）、Mixed（HTTP / SOCKS5）；首次安装默认生成 1 个 Hysteria2 节点。
- **草稿 → 应用配置**：新增、删除或重置节点凭证先保存在草稿中，点击「应用配置」统一校验并原子重载，避免中途泄漏未生效凭证。
- **原生订阅**：提供 `singbox.json`（sing-box 1.14+ 格式）订阅链接与二维码，单节点支持分享链接、配置 JSON 与二维码。
- **省心维护**：面板一键检查更新并升级，一键更新 sing-box 内核，可开启每周自动更新。
- **管理面板**：React + Go 单二进制，默认浅色 / 深色双皮肤，中文 / English 双语。

## 常用命令

| 命令 | 说明 |
| --- | --- |
| `singboxgate` | 打开交互管理菜单 |
| `singboxgate status` | 查看运行状态、证书与端口 |
| `singboxgate info` | 查看节点分享链接与面板地址 |
| `singboxgate sub` | 查看订阅链接 |
| `singboxgate reset-sub` | 更换订阅链接（旧链接立即失效） |
| `singboxgate reset-password` | 随机重置面板密码 |
| `singboxgate restart` | 校验配置并重启 sing-box |
| `singboxgate log` | 查看最近服务日志 |
| `singboxgate cert [domain]` | 切换证书模式或更换域名 / IP |
| `singboxgate update` | 更新 sing-box 内核与面板 |
| `singboxgate lang [zh\|en]` | 切换命令行语言 |
| `singboxgate uninstall` | 卸载（不修改防火墙规则） |
