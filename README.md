<p align="center">
  <img src="web/public/brand/singgate.svg" width="88" height="88" alt="SingGate" />
</p>

<h1 align="center">SingGate</h1>

<p align="center"><b>中文</b> · <a href="README.en.md">English</a></p>

<p align="center">SingGate · 主打全量安全的 sing-box 代理与 VPN 网关面板</p>

<p align="center">
  <img alt="Platform: Linux" src="https://img.shields.io/badge/platform-Ubuntu%20%7C%20Debian%20%7C%20Rocky%20%7C%20Alma%20%7C%20Fedora%20%7C%20CentOS-blue" />
  <img alt="Init: systemd" src="https://img.shields.io/badge/init-systemd-blue" />
  <img alt="Source: v0.40" src="https://img.shields.io/badge/source-v0.40-1d6fe0" />
  <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green" />
</p>

## 能做什么

- **一条命令装好全量安全网关**：在常见 Linux VPS 上一键部署最新 sing-box 内核与 HTTPS 管理面板，默认强认证与真实证书校验，装完直接输出客户端可用订阅。
- **五种 HTTPS 证书方式**：基于 sing-box 原生证书提供者，支持 **IP 证书**（默认，免域名、免 Cloudflare，Let's Encrypt 短期证书自动续期）、**端口模式**（80 端口验证）、**Cloudflare DNS**（无需开放 80 端口，支持泛域名）、**Cloudflare Origin CA**（15 年期 ECC 源站证书，适用于 CDN 代理）以及**手动证书**。仅换证保留节点和订阅；更换服务器地址会重建默认节点并更换订阅链接，面板密码和端口保持不变。
- **多种安全协议与特性**：Hysteria2（支持 Salamander / Gecko 混淆、BBR 拥塞配置与 HTTP/3 伪装）、TUIC、AnyTLS、NaiveProxy、Snell v6、ShadowTLS v3（内置 Shadowsocks `aes-256-gcm` 回环链路）、VMess + TLS + HTTPUpgrade（支持 CDN）、原版 Shadowsocks（`aes-256-gcm`）和 Mixed（HTTP / SOCKS5）。节点页与集群节点清单自动标注 **sing-box / Clash** 兼容性标签，并支持一键「刷新节点」同步集群与复检兼容性。
- **草稿 → 应用配置**：节点、出站与分流改动先保存在草稿中，点击「应用配置」统一经 `sing-box check` 校验并原子重载，未生效凭证不会泄漏到订阅。
- **双客户端订阅（sing-box + Clash）**：首页订阅卡片支持一键切换 **sing-box**（原生 `singbox.json`，原生 TUN 协议栈、乐观 DNS 缓存与本地托管 `.srs` 规则集）与 **Clash / Mihomo**（单文件 ACL4SSR `clash.yaml`，自动过滤 NaiveProxy / Hysteria2 Gecko 等 Clash 不支持的节点），支持扫码一键导入。
- **服务端分流**：新安装或恢复默认分流时提供六组英文规则，初始均为直连，支持拖拽排序与在 Dashboard 中实时切换出站。可按行填写公网 HTTPS 的 `.srs` 地址，保存草稿时下载，应用后读取本地文件。
- **服务端出站**：支持常见分享链接、sing-box JSON 和 HTTPS 订阅，导入后的节点会生成可复制的标准分享链接；NaiveProxy 使用社区兼容的 `naive+https://` 格式。
- **多成员集群**：在「集群 → 添加已有面板」输入另一台 SingGate 或 ClashGate 的 HTTPS 地址和密码，即可双向互联、免登并使用服务端出站。可设置本机名称、导入兼容节点（自动标注 sing-box / Clash 兼容性），配置同步仅限同项目。
- **省心运维与远程控制**：面板一键检查更新与升级、一键更新 sing-box 内核、可选每周自动更新；支持**官方 sing-box 客户端远程控制**（`/singbox-api` 独立 Bearer 密钥）、可移植配置**备份与恢复**、**MCP API**（默认关闭）、自定义服务端配置（支持 JSON 格式化与 `sing-box schema` 下载）以及首页 **sing-box-dashboard** 运行状态面板。
- **双语三肤**：Go + React 单二进制，提供默认浅色 / 深色 / 液态玻璃皮肤与中文 / English 界面。

## 一键安装

在 Linux VPS 的 Bash 中以 root 身份运行。自动安装最新正式 Release。

```bash
curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install-latest.sh | bash
```

手动安装可从 [最新 Release](https://github.com/ClashGate/SingGate/releases/latest) 下载安装包和校验文件，详见 [INSTALL.md](INSTALL.md)。

## 常用命令

直接执行 `singgate` 打开交互菜单，或使用以下子命令：

### 日常

| 命令 | 说明 |
| --- | --- |
| `singgate status` | 查看运行状态、证书与监听端口 |
| `singgate info` | 查看节点分享链接与面板地址 |
| `singgate log` | 查看最近服务日志 |
| `singgate restart` | 校验配置后重启 sing-box 内核 |

### 订阅与面板

| 命令 | 说明 |
| --- | --- |
| `singgate sub` | 查看订阅链接 |
| `singgate reset-sub` | 更换订阅链接，旧链接立即失效 |
| `singgate reset-password` | 随机重置面板密码 |
| `singgate cert [域名]` | 切换证书模式或更换域名 / IP |

### 更新与维护

默认安装正式版；正式版与测试版均统一采用最新 sing-box 预览内核以保证全量特性一致。在「设置 → 更新通道」确认切换后，面板会立即更新并短暂重启。

从 0.33 起，正式版与测试版共用连续数字版号。

| 命令 | 说明 |
| --- | --- |
| `singgate switch-channel test` / `singgate switch-channel stable` | 立即切换测试版或正式版 |
| `singgate update` | 更新 sing-box 内核与 SingGate 面板 |
| `singgate lang [zh\|en]` | 切换命令行语言 |
| `singgate help` | 查看全部子命令 |

### 卸载

| 命令 | 说明 |
| --- | --- |
| `singgate uninstall` | 卸载（不修改防火墙规则） |

## 目录

都在 `/etc/singgate/`：

- `sing-box`：代理内核可执行文件
- `bin/singgate`：面板与命令行单二进制（软链至 `/usr/local/bin/singgate`）
- `config.json`：编译后的服务端配置
- `state.json` / `panel.json` / `cluster.json`：面板状态、鉴权与集群信任信息
- `acme/`：sing-box 自动签发与续期的 HTTPS 证书
- `certs/`：手动证书模式使用的 `fullchain.pem` 与 `privkey.pem`
- `client/`：本地客户端 `singbox.json` 与 `clash.yaml` 备份

## 致谢

- [sing-box](https://github.com/SagerNet/sing-box) — 代理核心与内置 ACME 证书
- [ACL4SSR](https://github.com/ACL4SSR/ACL4SSR) — ACL4SSR 分流规则与命名
- [Tower](https://github.com/pengchujin/tower) — ACL4SSR sing-box `.srs` 转制规则
- [sing-box-dashboard](https://github.com/SagerNet/sing-box-dashboard) — 运行状态面板
- [React](https://react.dev/) — 面板界面
- [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) — 样式
- [Lucide](https://github.com/lucide-icons/lucide) — 图标

## 许可

仅供网络与自动化技术学习研究，请遵守所在地法律。MIT License.
