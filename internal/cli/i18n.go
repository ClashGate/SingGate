package cli

import (
	"fmt"
	"os"
	"strings"
)

// CLILang holds zh or en translations for CLI messages.
var cliEN = map[string]string{

	"请输入 SingGate 目录之外的证书和私钥绝对路径":                "Enter absolute paths outside the SingGate directory",
	"未找到证书或私钥，请检查路径和读取权限":                        "Check certificate and private key paths and read permissions",
	"证书已过期或尚未生效":                                 "Certificate expired or not yet valid",
	"请检查 PEM 格式以及证书与私钥是否匹配":                      "Check the PEM format and certificate/key match",
	"请使用证书覆盖的域名或本机 IP":                           "Use a domain or local IP covered by this certificate",
	"请用 --domain 指定证书覆盖的具体地址":                    "Specify an address covered by the certificate using --domain",
	"请选择地址编号或输入证书覆盖的具体域名（q 取消）：":                 "Choose an address number or type a covered hostname (q to cancel): ",
	"1. 使用服务器已有证书\n2. 上传证书文件\n请选择 [1/2]（q 取消）：":  "1. Use existing server files\n2. Upload files\nChoose [1/2] (q to cancel): ",
	"证书链绝对路径：":                                   "Certificate chain absolute path: ",
	"私钥绝对路径：":                                    "Private key absolute path: ",
	"证书目录已就绪：%s，请上传 fullchain.pem 和 privkey.pem": "Directory ready: %s. Upload fullchain.pem and privkey.pem",
	"上传后按回车检测（q 取消）：":                            "Press Enter after uploading (q to cancel): ",
	"HTTPS 证书已过期，面板可能无法正常访问。":                    "The HTTPS certificate has expired. The panel may be inaccessible.",
	"未找到有效的 HTTPS 证书。":                           "No valid HTTPS certificate found.",
	"1. 自动修复证书（推荐）\n2. 更换证书模式\n3. 稍后处理":          "1. Repair certificate (recommended)\n2. Change certificate mode\n3. Later",
	"请选择 [1-3]：":                                 "Select [1-3]: ",
	"请更新手动证书或自定义配置后重启服务。":                        "Update the manual certificate or custom configuration and restart the service.",
	"修复失败，请运行 singgate log 查看原因。":                "Repair failed. Run singgate log for details.",
	"证书校验通过，请重新打开面板。":                            "Certificate verified. Reopen the panel.",
	"请先在面板迁移旧版手动配置":                              "Migrate the legacy manual configuration in the panel first",
	"当前配置含直接编辑的内容，已保留，待在面板应用后才会覆盖":               "This configuration has direct edits and was kept. It is replaced only when you apply from the panel.",

	"尚未安装，请先运行一键安装命令":             "Not installed yet. Run the one-click install command first.",
	"运行状态（SingGate v%s）":          "Status (SingGate v%s)",
	"  统一目录：%s":                   "  Install dir: %s",
	"  singbox 内核：%s  %s":         "  singbox core: %s  %s",
	"  管理面板：%s（%s，端口 %d）":         "  Panel: %s (%s, port %d)",
	"  证书模式：%s":                   "  Cert mode: %s",
	"  IP：%s":                     "  IP: %s",
	"  域名：%s":                     "  Domain: %s",
	"  证书到期：%s（%s，剩余 %d 天）":       "  Certificate expires: %s (%s, %d days left)",
	"  证书即将到期：请检查 singbox 自动续期日志": "  Certificate expiring soon: check singbox renewal logs",
	"  证书：缺失":                     "  Certificate: missing",
	"  节点端口：":                     "  Inbound ports:",
	"监听中":                         "listening",
	"未监听":                         "not listening",
	"运行中":                         "running",
	"已停止":                         "stopped",
	"失败":                          "failed",
	"未知":                          "unknown",
	"IP 证书":                       "IP certificate",
	"端口模式":                        "Port mode",
	"Cloudflare DNS":              "Cloudflare DNS",
	"手动证书":                        "Manual certificate",
	"节点分享链接（已生效）：":                "Node share links (live):",
	"  （暂无已生效节点）":                 "  (no live nodes)",
	"客户端配置备份：%s / %s":             "Local client configs: %s / %s",
	"管理面板：%s（端口 %d，用户名 admin）":                    "Panel: %s (port %d, username admin)",
	"singbox 订阅链接：%s":                             "singbox subscription URL: %s",
	"Clash 订阅链接：%s":                               "Clash subscription URL: %s",
	"singbox 订阅链接（链接即凭证，请勿外泄）：":                   "singbox subscription URL (treat as a secret):",
	"Clash 订阅链接（自动过滤 Clash 不支持的节点）：":              "Clash subscription URL (incompatible nodes auto-filtered):",
	"未找到订阅 token，可执行 singgate reset-sub 生成":       "No subscription token found; run `singgate reset-sub` to create one.",
	"新的订阅链接（旧链接已失效）：":                             "New subscription URL (old link is now invalid):",
	"管理面板：%s\n用户名：admin\n新密码：%s":                  "Panel: %s\nUsername: admin\nNew password: %s",
	"正在校验配置并重启 singbox 内核…":                       "Validating config and restarting singbox core...",
	"配置校验未通过，未重启：":                                "Config validation failed; core was not restarted:",
	"重启失败：":                                       "Restart failed:",
	"singbox 内核已重启（状态：%s）":                        "singbox core restarted (status: %s)",
	"已切换命令行语言为：%s":                                "CLI language switched to: %s",
	"不支持的语言（仅支持 zh 或 en）":                         "Unsupported language (use zh or en).",
	"确定卸载 SingGate？所有配置与节点将被删除（不会修改防火墙规则） [y/N]：": "Uninstall SingGate? All configs and nodes will be removed (firewall rules are untouched) [y/N]: ",
	"已取消":            "Cancelled.",
	"正在卸载 SingGate…": "Uninstalling SingGate...",
	"已卸载 SingGate。":  "SingGate has been uninstalled.",
	"确定更换订阅链接？旧链接会立即失效 [y/N]：":    "Rotate subscription URL? The old link stops working immediately [y/N]: ",
	"确定重置面板密码？当前登录会话将失效 [y/N]：":   "Reset panel password? All signed-in sessions will be logged out [y/N]: ",
	"正在检查并更新 SingGate 与 singbox…": "Checking and updating SingGate and singbox...",
	"singbox 已是最新版本：%s":           "singbox is already up to date: %s",
	"singbox 已更新：%s -> %s":        "singbox updated: %s -> %s",
	"singbox 更新失败（已跳过，继续更新面板）：%s": "singbox update failed (skipped, continuing panel update): %s",
	"SingGate 面板已是最新版本：v%s":       "SingGate panel is already up to date: v%s",
	"更新完成。": "Update complete.",
	"未能准备内置规则集，首次启动可能需要联网下载：%v": "Could not prepare bundled rules. First startup may need network access. %v",
	"面板存在未应用的草稿，已保留当前线上配置未覆盖":   "Unapplied panel drafts detected; live config kept unchanged.",
	"请输入选项编号：": "Select an option: ",
	"无效选项":     "Invalid choice.",
	"按回车返回菜单…": "Press Enter to return to menu...",
	"面板存在未应用的草稿，请先在面板应用或丢弃后再更换证书": "Unapplied panel drafts detected. Apply or discard them in the panel first.",
	"当前证书：%s（%s）":                                "Current certificate: %s (%s)",
	"请选择新的证书方式：":                                 "Choose a new certificate mode:",
	"  1) IP 证书（无需域名，TCP 80 或 443）":              "  1) IP certificate (no domain needed, TCP 80 or 443)",
	"  2) 端口模式（单域名，需解析到本机并开放 TCP 80 或 443）":      "  2) Port mode (single domain pointing here, TCP 80 or 443)",
	"  3) Cloudflare DNS（DNS-01，支持泛域名，无需 80 端口）": "  3) Cloudflare DNS (DNS-01, supports wildcard, no port 80 needed)",
	"  4) 手动证书（使用已有证书或上传文件）":                     "  4) Manual certificate (existing files or upload)",
	"请选择 [1-4]：":                                 "Choose [1-4]: ",
	"请输入新的域名（或 IP）：":                             "Enter new domain (or IP): ",
	"请输入 Cloudflare API Token（留空复用已保存的 Token）：":  "Enter Cloudflare API Token (blank to reuse saved token): ",
	"请输入 Cloudflare API Token：":                  "Enter Cloudflare API Token: ",
	"域名或 IP 格式无效":                                "Invalid domain or IP address.",
	"IP 地址无法使用 DNS-01 模式":                        "IP addresses cannot use DNS-01 mode.",
	"泛域名 *.xxx 仅支持 Cloudflare DNS 或手动证书模式":       "Wildcard domains (*.xxx) require Cloudflare DNS or Manual mode.",
	"需要提供有效的 Cloudflare API Token":               "A valid Cloudflare API Token is required.",
	"正在验证 Cloudflare API Token…":                 "Verifying Cloudflare API Token...",
	"Cloudflare Token 校验失败：%s":                   "Cloudflare Token verification failed: %s",
	"域名 %s 未解析到本机公网 IP（当前解析：%s）":                 "Domain %s does not resolve to this server's public IP (resolved: %s).",
	"TCP 80 和 443 均被占用，请使用域名和 DNS API":           "TCP 80 and 443 are busy. Use a domain and DNS API.",
	"手动证书校验失败：%s":                                "Manual certificate validation failed: %s",
	"将切换到：%s（%s）":                                "Switching to: %s (%s)",
	"保留现有节点、密码和订阅令牌。换址后请在客户端更新订阅地址。":             "Existing nodes, passwords and subscription token are preserved. Update the subscription host in your clients.",
	"确认继续？ [y/N]：":                               "Proceed? [y/N]: ",
	"正在签发/验证新证书（最多等待 120 秒）…":                    "Issuing / verifying new certificate (up to 120s)...",
	"新证书获取失败，已自动回滚原配置：%s":                        "Failed to obtain new certificate; rolled back previous config: %s",
	"证书切换完成！":                                    "Certificate switch complete!",
	"新面板地址：%s（密码与端口保持不变）":                        "New panel URL: %s (password and port unchanged)",
	"新订阅链接：%s":                                   "New subscription URL: %s",
	"当前无变更（域名与证书模式均未改变）":                         "No changes (domain and certificate mode are unchanged).",
	"另一个更新任务正在运行，请稍后再试":                          "Another update is already running; try again later.",
	"SingGate 面板更新失败：%s":                         "SingGate panel update failed: %s",
	"SingGate 面板已更新：v%s -> v%s":                  "SingGate panel updated: v%s -> v%s",
	"新配置未通过校验（sing-box check），已保留当前配置：%s":        "The new config failed sing-box check; kept the current config: %s",
	"新内核启动失败，已恢复原内核":                             "The new core failed to start; restored the previous core.",
	"新版本面板收尾失败：%w":                               "The new panel version could not finish the update: %w",
	"新内核启动失败且无法恢复原内核：%s":                         "The new core failed to start and the previous core could not be restored: %s",
	"新内核启动失败，恢复原内核后重启仍失败：%s":                     "The new core failed to start; restarting the restored previous core also failed: %s",
}

type printer struct {
	lang string
}

func detectLang(savedLang string) string {
	for _, v := range []string{os.Getenv("SINGGATE_LANG"), savedLang, os.Getenv("LC_ALL"), os.Getenv("LANG")} {
		low := strings.ToLower(strings.TrimSpace(v))
		if strings.HasPrefix(low, "en") {
			return "en"
		}
		if strings.HasPrefix(low, "zh") {
			return "zh"
		}
	}
	return "zh"
}

func (p printer) t(zh string) string {
	if p.lang == "en" {
		if en, ok := cliEN[zh]; ok {
			return en
		}
	}
	return zh
}

func (p printer) printf(zh string, args ...any) {
	fmt.Printf(p.t(zh)+"\n", args...)
}

func (p printer) prompt(zh string) string {
	fmt.Print(p.t(zh))
	var line string
	_, _ = fmt.Scanln(&line)
	return strings.TrimSpace(line)
}
