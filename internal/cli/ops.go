package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/panel"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

var (
	updateCoreForCLI     = update.UpdateCore
	updateSelfForCLI     = update.UpdateSelf
	validateConfigForCLI = config.ValidateConfigFile
	restartCoreForCLI    = update.RestartCoreAndWait
	restoreCoreForCLI    = update.RestoreOldCore
	dropCoreForCLI       = update.DropOldCore
)

func cmdStatus(paths config.Paths, pr printer) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	coreSt := config.QueryCoreStatus(paths)
	panelAct := systemdActive(config.PanelService)
	certInfo := config.InspectCert(paths, st.Settings)

	pr.printf("运行状态（SingGate v%s）", version.Running)
	pr.printf("  统一目录：%s", paths.Root)
	pr.printf("  singbox 内核：%s  %s", formatSvcState(coreSt.Active, pr), coreSt.Version)
	pr.printf("  管理面板：%s（%s，端口 %d）", formatSvcState(panelAct, pr), config.PanelBaseURL(st.Settings), st.Settings.PanelPort)
	pr.printf("  证书模式：%s", certModeLabel(st.Settings.CertMode, pr))
	if config.IsIP(st.Settings.Domain) {
		pr.printf("  IP：%s", st.Settings.Domain)
	} else {
		pr.printf("  域名：%s", st.Settings.Domain)
	}
	if certInfo.Present && certInfo.DaysLeft != nil {
		pr.printf("  证书到期：%s（%s，剩余 %d 天）", certInfo.Expires, certInfo.Issuer, *certInfo.DaysLeft)
		if *certInfo.DaysLeft < certInfo.WarnDays {
			pr.printf("  证书即将到期：请检查 singbox 自动续期日志")
		}
	} else {
		pr.printf("  证书：缺失")
	}

	pr.printf("  节点端口：")
	for _, n := range st.Live {
		stText := pr.t("未监听")
		if coreSt.ListeningPorts[n.Port] {
			stText = pr.t("监听中")
		}
		fmt.Printf("    %-18s %-6d %s\n", n.Name, n.Port, stText)
	}
	return nil
}

func cmdInfo(paths config.Paths, pr printer) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	auth, err := config.LoadPanelAuth(paths)
	if err != nil {
		return err
	}

	pr.printf("节点分享链接（已生效）：")
	if len(st.Live) == 0 {
		pr.printf("  （暂无已生效节点）")
	} else {
		for _, n := range st.Live {
			fmt.Printf("  [%s] %s\n", n.Name, config.BuildShareURI(n, st.Settings))
		}
	}
	pr.printf("客户端配置备份：%s / %s", filepath.Join(paths.ClientDir, "singbox.json"), filepath.Join(paths.ClientDir, "clash.yaml"))
	pr.printf("管理面板：%s（端口 %d，用户名 admin）", config.PanelBaseURL(st.Settings), st.Settings.PanelPort)
	if subURL := config.SubscriptionURL(st.Settings, auth.SubToken); subURL != "" {
		pr.printf("singbox 订阅链接：%s", subURL)
	}
	if clashURL := config.ClashSubscriptionURL(st.Settings, auth.SubToken); clashURL != "" {
		pr.printf("Clash 订阅链接：%s", clashURL)
	}
	return nil
}

func cmdSub(paths config.Paths, pr printer) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	auth, err := config.LoadPanelAuth(paths)
	if err != nil {
		return err
	}
	if auth.SubToken == "" {
		return errors.New(pr.t("未找到订阅 token，可执行 singgate reset-sub 生成"))
	}
	pr.printf("singbox 订阅链接（链接即凭证，请勿外泄）：")
	fmt.Printf("  %s\n", config.SubscriptionURL(st.Settings, auth.SubToken))
	pr.printf("Clash 订阅链接（自动过滤 Clash 不支持的节点）：")
	fmt.Printf("  %s\n", config.ClashSubscriptionURL(st.Settings, auth.SubToken))
	return nil
}

func cmdResetSub(paths config.Paths, pr printer, confirm bool) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	if confirm {
		ans := strings.ToLower(pr.prompt("确定更换订阅链接？旧链接会立即失效 [y/N]："))
		if !strings.HasPrefix(ans, "y") {
			pr.printf("已取消")
			return nil
		}
	}
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	auth, err := config.LoadPanelAuth(paths)
	if err != nil {
		return err
	}
	auth.SubToken = config.TokenHex(24)
	if err := config.SavePanelAuth(paths, auth); err != nil {
		return err
	}
	// Drop any pending panel link rotation so Apply won't overwrite this CLI change later.
	if st.PendingSubToken != "" {
		st.PendingSubToken = ""
		_ = config.SaveState(paths, st)
	}
	restartPanelIfRunning()
	pr.printf("新的订阅链接（旧链接已失效）：")
	fmt.Printf("  %s\n", config.SubscriptionURL(st.Settings, auth.SubToken))
	return nil
}

func cmdResetPassword(paths config.Paths, pr printer, confirm bool) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	if confirm {
		ans := strings.ToLower(pr.prompt("确定重置面板密码？当前登录会话将失效 [y/N]："))
		if !strings.HasPrefix(ans, "y") {
			pr.printf("已取消")
			return nil
		}
	}
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	auth, err := config.LoadPanelAuth(paths)
	if err != nil {
		return err
	}
	newPass := config.TokenURLSafe(12)
	hash, err := config.HashPassword(newPass)
	if err != nil {
		return err
	}
	auth.PasswordHash = hash
	if err := config.SavePanelAuth(paths, auth); err != nil {
		return err
	}
	// Invalidate all browser sessions immediately.
	_ = os.Remove(paths.Sessions)
	restartPanelIfRunning()
	pr.printf("管理面板：%s\n用户名：admin\n新密码：%s", config.PanelBaseURL(st.Settings), newPass)
	return nil
}

func cmdRestart(paths config.Paths, pr printer) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	pr.printf("正在校验配置并重启 singbox 内核…")
	if out, err := config.ValidateConfigFile(paths, paths.ConfigJSON); err != nil {
		return fmt.Errorf("%s\n%s", pr.t("配置校验未通过，未重启："), out)
	}
	if out, err := config.RestartCore(); err != nil {
		return fmt.Errorf("%s %s", pr.t("重启失败："), out)
	}
	time.Sleep(1 * time.Second)
	coreSt := config.QueryCoreStatus(paths)
	pr.printf("singbox 内核已重启（状态：%s）", formatSvcState(coreSt.Active, pr))
	return nil
}

func cmdLog() error {
	if runtime.GOOS != "linux" {
		fmt.Println("journalctl is available on Linux systemd hosts.")
		return nil
	}
	out, err := exec.Command("journalctl", "-u", config.CoreService, "-u", config.PanelService, "-n", "80", "--no-pager").CombinedOutput()
	fmt.Print(panel.RedactPathForLog(string(out)))
	return err
}

func cmdLang(paths config.Paths, pr printer, arg string) error {
	target := strings.ToLower(strings.TrimSpace(arg))
	if target == "" {
		fmt.Println("1) 中文 (zh)")
		fmt.Println("2) English (en)")
		c := pr.prompt("[1/2]: ")
		if c == "2" {
			target = "en"
		} else {
			target = "zh"
		}
	}
	if target != "zh" && target != "en" {
		return errors.New(pr.t("不支持的语言（仅支持 zh 或 en）"))
	}
	if config.IsInstalled(paths) {
		unlock, lockErr := update.AcquireLock(paths)
		if lockErr != nil {
			return lockErr
		}
		defer unlock()
		st, err := config.LoadState(paths)
		if err == nil {
			st.Settings.Lang = target
			if err := config.SaveState(paths, st); err != nil {
				return err
			}
		}
	}
	newPr := printer{lang: target}
	label := "中文"
	if target == "en" {
		label = "English"
	}
	newPr.printf("已切换命令行语言为：%s", label)
	return nil
}

func cmdUninstall(paths config.Paths, pr printer, yes bool) error {
	if !yes {
		ans := strings.ToLower(pr.prompt("确定卸载 SingGate？所有配置与节点将被删除（不会修改防火墙规则） [y/N]："))
		if !strings.HasPrefix(ans, "y") {
			pr.printf("已取消")
			return nil
		}
	}
	pr.printf("正在卸载 SingGate…")
	if runtime.GOOS == "linux" {
		_ = exec.Command("systemctl", "disable", "--now", config.PanelService).Run()
		_ = exec.Command("systemctl", "disable", "--now", config.CoreService).Run()
		_ = os.Remove("/etc/systemd/system/" + config.PanelService + ".service")
		_ = os.Remove("/etc/systemd/system/" + config.CoreService + ".service")
		_ = exec.Command("systemctl", "daemon-reload").Run()
		_ = os.Remove("/usr/local/bin/singgate")
	}
	// Never touch ufw / firewalld rules on uninstall.
	if paths.Root != "" && paths.Root != "/" {
		if err := os.RemoveAll(paths.Root); err != nil {
			return err
		}
	}
	pr.printf("已卸载 SingGate。")
	return nil
}

// cmdUpdate copies ClashGate's `clashgate update` (do_update): one run at a time, the sing-box core
// first (skipped when already the latest; a failure never stops the panel update and is reported to the
// panel through core-update-failed), then the SingGate binary, then the live config is recompiled and
// the services restarted. The panel's 升级 button and auto update run this detached.
func cmdUpdate(paths config.Paths, pr printer) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	release, err := update.AcquireLock(paths)
	if err != nil {
		return errors.New(pr.t("另一个更新任务正在运行，请稍后再试"))
	}
	defer release()
	pr.printf("正在检查并更新 SingGate 与 singbox…")

	// 1. sing-box core
	coreUpdated := false
	if res, err := updateCoreForCLI(paths, update.CoreOptions{}); err != nil {
		pr.printf("singbox 更新失败（已跳过，继续更新面板）：%s", err.Error())
		update.MarkCoreFailed(paths, err.Error())
	} else {
		update.ClearCoreFailed(paths)
		if res.Changed {
			coreUpdated = true
			from := res.From
			if from == "" {
				from = "-"
			}
			pr.printf("singbox 已更新：%s -> %s", from, res.To)
		} else {
			pr.printf("singbox 已是最新版本：%s", res.To)
		}
	}

	// 2. SingGate binary from GitHub Releases
	selfUpdated := false
	if res, err := updateSelfForCLI(paths, update.PanelSlug()); err != nil {
		pr.printf("SingGate 面板更新失败：%s", err.Error())
		return fmt.Errorf(pr.t("SingGate 面板更新失败：%s"), err.Error())
	} else if res.Changed {
		selfUpdated = true
		pr.printf("SingGate 面板已更新：v%s -> v%s", res.From, res.To)
	} else {
		pr.printf("SingGate 面板已是最新版本：v%s", version.Running)
	}

	// 3. A new binary finishes the update itself, so the config is compiled by the new version.
	// Keep `update-finish [--core-updated]` stable: the previous version calls it on the next one.
	if selfUpdated && runtime.GOOS == "linux" {
		args := []string{"update-finish"}
		if coreUpdated {
			args = append(args, "--core-updated")
		}
		cmd := exec.Command(paths.SelfBin, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf(pr.t("新版本面板收尾失败：%w"), err)
		}
		return nil
	}
	return finishUpdate(paths, pr, coreUpdated, selfUpdated)
}

// cmdUpdateFinish is called by the previous binary after it installed this one.
func cmdUpdateFinish(paths config.Paths, pr printer, args []string) error {
	fs := flag.NewFlagSet("update-finish", flag.ContinueOnError)
	coreUpdated := fs.Bool("core-updated", false, "the singbox core binary was replaced")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return finishUpdate(paths, pr, *coreUpdated, true)
}

func finishUpdate(paths config.Paths, pr printer, coreUpdated, restartPanel bool) error {
	// Recompile the live config only when there are no unapplied panel drafts (ClashGate 1.35).
	if err := config.PrepareServerRuleSets(paths); err != nil {
		pr.printf("未能准备内置规则集，首次启动可能需要联网下载：%v", err)
	}
	cfgChanged, err := ensureRuntimeAPIState(paths)
	if err != nil {
		return err
	}
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	if !st.CustomActive() {
		if len(config.ComputePending(st)) > 0 || st.ManualConfig {
			if st.ManualConfig {
				pr.printf("当前配置含直接编辑的内容，已保留，待在面板应用后才会覆盖")
			} else {
				pr.printf("面板存在未应用的草稿，已保留当前线上配置未覆盖")
			}
		} else {
			compiled, err := panel.CompileLiveServer(paths, st, st.Settings)
			if err != nil {
				return err
			}
			old, _ := os.ReadFile(paths.ConfigJSON)
			if !bytes.Equal(old, compiled) {
				tmpPath := paths.ConfigJSON + ".new"
				if err := config.AtomicWrite(tmpPath, compiled, 0o640); err != nil {
					return err
				}
				out, err := validateConfigForCLI(paths, tmpPath)
				if err != nil {
					_ = os.Remove(tmpPath)
					return fmt.Errorf(pr.t("新配置未通过校验（sing-box check），已保留当前配置：%s"), out)
				}
				if err := os.Rename(tmpPath, paths.ConfigJSON); err != nil {
					_ = os.Remove(tmpPath)
					return err
				}
				cfgChanged = true
			}
		}
	}

	if runtime.GOOS == "linux" {
		// A new core binary needs a restart. Otherwise reload only when the config changed:
		// a sing-box reload drops every connection.
		if coreUpdated || systemdActive(config.CoreService) != "active" {
			if out, err := restartCoreForCLI(paths); err != nil {
				if !coreUpdated {
					return fmt.Errorf("%w: %s", err, out)
				}
				if !restoreCoreForCLI(paths) {
					return fmt.Errorf(pr.t("新内核启动失败且无法恢复原内核：%s"), out)
				}
				restoreOut, restoreErr := config.RestartCore()
				if restoreErr != nil {
					return fmt.Errorf(pr.t("新内核启动失败，恢复原内核后重启仍失败：%s"), restoreOut)
				}
				dropCoreForCLI(paths)
				update.MarkCoreFailed(paths, "new core did not start")
				return fmt.Errorf("%s", pr.t("新内核启动失败，已恢复原内核"))
			}
		} else if cfgChanged {
			if out, err := exec.Command("systemctl", "reload", config.CoreService).CombinedOutput(); err != nil {
				return fmt.Errorf("%w: %s", err, out)
			}
		}
		if coreUpdated {
			dropCoreForCLI(paths)
		}
		if restartPanel {
			restartPanelIfRunning()
		}
	}
	pr.printf("更新完成。")
	return nil
}

// cmdInstallInit initializes state.json, panel.json, config.json, and 1 default Hysteria2 node.
// Called by install.sh; sensitive values like CF_TOKEN are read from SG_CF_TOKEN env var (never CLI flags).
func cmdInstallInit(paths config.Paths, args []string) error {
	fs := flag.NewFlagSet("install-init", flag.ContinueOnError)
	var source config.ManualSource
	fs.StringVar(&source.Cert, "cert-file", "", "external certificate")
	fs.StringVar(&source.Key, "key-file", "", "external key")
	certMode := fs.String("cert-mode", "ip", "ip|port|dns|manual")
	domain := fs.String("domain", "", "domain or public IP")
	serverIP := fs.String("server-ip", "", "detected server public IP")
	tlsEnv := fs.String("tls", "production", "production|staging")
	acmeServer := fs.String("acme-server", "", "custom ACME directory URL")
	email := fs.String("email", "", "ACME email")
	panelPort := fs.Int("panel-port", 0, "panel HTTPS port")
	lang := fs.String("lang", "zh", "default language zh|en")
	outFile := fs.String("out-secrets", "", "0600 JSON output file for one-time install summary")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfToken := strings.TrimSpace(os.Getenv("SG_CF_TOKEN"))
	cm := config.CertMode(strings.ToLower(strings.TrimSpace(*certMode)))
	if cm != config.CertModeIP && cm != config.CertModePort && cm != config.CertModeDNS && cm != config.CertModeManual {
		return fmt.Errorf("invalid cert mode: %s", *certMode)
	}
	dom := strings.TrimSpace(*domain)
	if dom == "" {
		dom = strings.TrimSpace(*serverIP)
	}
	if dom == "" {
		return errors.New("domain or server-ip is required")
	}

	used := map[int]bool{80: true, 443: true}
	pPort := *panelPort
	if pPort > 0 && (cm == config.CertModeIP || cm == config.CertModePort) && (pPort == 80 || pPort == 443) {
		return fmt.Errorf("panel port %d conflicts with ACME validation in %s mode", pPort, cm)
	}
	if pPort <= 0 {
		p, err := config.PickPort(used, []string{"tcp"}, config.PortIsAvailable)
		if err != nil {
			return err
		}
		pPort = p
	}
	used[pPort] = true

	loopbackPort := func(port int, _ []string) bool {
		ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return false
		}
		_ = ln.Close()
		return true
	}
	clashPort, err := config.PickPort(used, []string{"tcp"}, loopbackPort)
	if err != nil {
		return err
	}
	used[clashPort] = true
	apiPort, err := config.PickPort(used, []string{"tcp"}, loopbackPort)
	if err != nil {
		return err
	}
	used[apiPort] = true

	te := config.TLSProduction
	if strings.EqualFold(*tlsEnv, "staging") {
		te = config.TLSStaging
	}
	defLang := "zh"
	if strings.EqualFold(*lang, "en") {
		defLang = "en"
	}

	if cm == config.CertModeManual {
		if _, err := config.ValidateCertPair(paths.ManualCertPath(), paths.ManualKeyPath(), dom); err != nil {
			return err
		}
	} else if source.External() {
		return errors.New("manual mode required")
	}
	settings := config.Settings{
		ManualSource:   source,
		CertMode:       cm,
		ACMETLSALPN:    (cm == config.CertModeIP || cm == config.CertModePort) && os.Getenv("SG_ACME_PORT") == "443",
		Domain:         dom,
		ServerIP:       strings.TrimSpace(*serverIP),
		TLSEnv:         te,
		ACMEServer:     strings.TrimSpace(*acmeServer),
		CFToken:        cfToken,
		Email:          strings.TrimSpace(*email),
		PanelPort:      pPort,
		ClashAPIPort:   clashPort,
		ClashAPISecret: config.TokenURLSafe(18),
		SingBoxAPIPort: apiPort,
		Lang:           defLang,
		ListenAddr:     config.ResolveListenAddr(config.Settings{ServerIP: *serverIP, Domain: dom}),
	}

	st := config.State{
		SchemaVersion: 1,
		Settings:      settings,
		Inbounds:      []config.Inbound{},
		Live:          []config.Inbound{},
	}

	// Owner decision: fresh install creates exactly 1 Hysteria2 node by default.
	hy2, err := config.BuildInbound(config.AddInboundInput{
		Kind: string(config.ProtoHysteria2),
	}, st, config.PortIsAvailable)
	if err != nil {
		return fmt.Errorf("create default Hysteria2 node: %w", err)
	}
	st.Inbounds = []config.Inbound{hy2}
	st.Live = config.CloneInbounds(st.Inbounds)

	rawPass := config.TokenURLSafe(12)
	pwHash, err := config.HashPassword(rawPass)
	if err != nil {
		return err
	}
	subTok := config.TokenHex(24)

	if err := os.MkdirAll(paths.Root, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.ACMEDir, 0o750); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.CertsDir, 0o750); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.ClientDir, 0o700); err != nil {
		return err
	}

	if err := config.PrepareServerRuleSets(paths); err != nil {
		return err
	}
	st.Routing = config.DefaultServerRouting(st.Settings.Lang)
	st.LiveRouting = st.Routing.Clone()
	compiled, err := config.CompileRoutedServer(paths, st.Settings, st.Live, st.LiveSources, st.LiveRouting)
	if err != nil {
		return err
	}
	if err := config.AtomicWrite(paths.ConfigJSON, compiled, 0o640); err != nil {
		return err
	}
	if out, err := config.ValidateConfigFile(paths, paths.ConfigJSON); err != nil {
		return fmt.Errorf("sing-box check failed: %v\n%s", err, out)
	}
	if err := config.SaveState(paths, st); err != nil {
		return err
	}
	if err := config.SavePanelAuth(paths, config.PanelAuth{
		Username:     "admin",
		PasswordHash: pwHash,
		SubToken:     subTok,
		PanelPort:    pPort,
	}); err != nil {
		return err
	}
	if cliRaw, err := config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, st.ImportedNodes...); err == nil {
		_ = config.AtomicWrite(filepath.Join(paths.ClientDir, "singbox.json"), cliRaw, 0o600)
	}
	if clashRaw, err := config.CompileClientClashConfig(st.Settings, st.Live, st.ImportedNodes...); err == nil {
		_ = config.AtomicWrite(filepath.Join(paths.ClientDir, "clash.yaml"), clashRaw, 0o600)
	}

	summary := map[string]any{
		"panel_port":    pPort,
		"panel_url":     config.PanelBaseURL(settings),
		"sub_url":       config.SubscriptionURL(settings, subTok),
		"clash_sub_url": config.ClashSubscriptionURL(settings, subTok),
		"sub_token":     subTok,
		"username":      "admin",
		"password":      rawPass,
		"node_name":     hy2.Name,
		"node_port":     hy2.Port,
		"fw_specs":      config.CollectFirewallSpecs(settings, st.Live),
	}
	sumBytes, _ := json.MarshalIndent(summary, "", "  ")
	if *outFile != "" {
		return config.AtomicWrite(*outFile, append(sumBytes, '\n'), 0o600)
	}
	fmt.Println(string(sumBytes))
	return nil
}

// cmdWaitCert blocks until sing-box ACME obtains a valid certificate or times out / core fails.
func cmdWaitCert(paths config.Paths, args []string) error {
	fs := flag.NewFlagSet("wait-cert", flag.ContinueOnError)
	timeoutSec := fs.Int("timeout", 120, "wait timeout in seconds")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	_, logOut, err := config.WaitForACMECert(paths, st.Settings, time.Duration(*timeoutSec)*time.Second)
	if err != nil {
		if logOut != "" {
			return fmt.Errorf("%w:\n%s", err, logOut)
		}
		return err
	}
	if config.ManagedACME(st.Settings) {
		pinned, err := panel.CompileLiveServer(paths, st, st.Settings)
		if err != nil {
			return err
		}
		tmp := paths.ConfigJSON + ".pin"
		defer os.Remove(tmp)
		if err := config.AtomicWrite(tmp, pinned, 0o640); err != nil {
			return err
		}
		if out, err := config.ValidateConfigFile(paths, tmp); err != nil {
			return fmt.Errorf("sing-box check failed: %v\n%s", err, out)
		}
		if err := os.Rename(tmp, paths.ConfigJSON); err != nil {
			return err
		}
		if out, err := config.ReloadOrRestartCore(paths, config.ExpectedCorePorts(st, panel.ClusterInboundPort(paths))); err != nil {
			return fmt.Errorf("reload failed: %v\n%s", err, out)
		}
	}
	return nil
}

func manualProblem(pr printer, err error) error {
	var detail string
	switch err.Error() {
	case "manual_path":
		detail = pr.t("请输入 SingGate 目录之外的证书和私钥绝对路径")
	case "manual_read":
		detail = pr.t("未找到证书或私钥，请检查路径和读取权限")
	case "manual_validity":
		detail = pr.t("证书已过期或尚未生效")
	case "manual_pair":
		detail = pr.t("请检查 PEM 格式以及证书与私钥是否匹配")
	default:
		detail = pr.t("请使用证书覆盖的域名或本机 IP")
	}
	return fmt.Errorf(pr.t("手动证书校验失败：%s"), detail)
}

func manualTarget(pr printer, m *config.ManualPair, explicit, current, ip string, interactive bool, reader *bufio.Reader) (string, error) {
	if explicit != "" {
		if !m.ValidTarget(explicit, current, ip) {
			return "", manualProblem(pr, errors.New("manual_target"))
		}
		return explicit, nil
	}
	c, e := m.Choices(context.Background(), current, ip)
	if e != nil {
		return "", manualProblem(pr, e)
	}
	if c.Host != "" {
		return c.Host, nil
	}
	if !interactive {
		return "", errors.New(pr.t("请用 --domain 指定证书覆盖的具体地址"))
	}
	for idx, h := range c.Hosts {
		fmt.Fprintf(os.Stderr, "%d) %s\n", idx+1, h)
	}
	if len(c.Wildcards) > 0 {
		fmt.Fprintln(os.Stderr, strings.Join(c.Wildcards, ", "))
	}
	for {
		fmt.Fprint(os.Stderr, pr.t("请选择地址编号或输入证书覆盖的具体域名（q 取消）："))
		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		line = strings.TrimSpace(line)
		if strings.EqualFold(line, "q") {
			return "", errors.New(pr.t("已取消"))
		}
		if n, err := strconv.Atoi(line); err == nil && n > 0 && n <= len(c.Hosts) {
			return c.Hosts[n-1], nil
		}
		if h := config.NormalizeHost(line); h != "" && m.ValidTarget(h, current, ip) {
			return h, nil
		}
		fmt.Fprintln(os.Stderr, pr.t("请使用证书覆盖的域名或本机 IP"))
	}
}

// The installer captures only the selected address on stdout.
func cmdVerifyCert(paths config.Paths, args []string) error {
	fs := flag.NewFlagSet("verify-cert", flag.ContinueOnError)
	domain := fs.String("domain", "", "domain or IP")
	ip := fs.String("server-ip", "", "detected IP")
	selectHost := fs.Bool("select", false, "select installation host")
	interactive := fs.Bool("interactive", false, "ask when multiple hosts match")
	var src config.ManualSource
	fs.StringVar(&src.Cert, "cert-file", "", "certificate chain")
	fs.StringVar(&src.Key, "key-file", "", "private key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !src.External() {
		config.AutoDiscoverManualCert(paths.CertsDir)
	}
	if !*selectHost {
		_, err := config.ValidateCertPair(paths.ManualCertPath(), paths.ManualKeyPath(), strings.TrimSpace(*domain))
		return err
	}
	pr := printer{lang: detectLang("")}
	m, err := config.ReadManual(paths, src, false)
	if err != nil {
		return manualProblem(pr, err)
	}
	h, err := manualTarget(pr, m, config.NormalizeHost(*domain), "", *ip, *interactive, bufio.NewReader(os.Stdin))
	if err != nil {
		return err
	}
	if err = m.Install(paths); err != nil {
		return err
	}
	fmt.Println(h)
	return nil
}

func chooseManual(paths config.Paths, pr printer, st config.State, explicit string, reader *bufio.Reader) (*config.ManualPair, string, error) {
	ask := func(msg string) string {
		fmt.Print(msg)
		line, _ := reader.ReadString('\n')
		return strings.TrimSpace(line)
	}
	for {
		var src config.ManualSource
		switch ask(pr.t("1. 使用服务器已有证书\n2. 上传证书文件\n请选择 [1/2]（q 取消）：")) {
		case "1":
			src.Cert = ask(pr.t("证书链绝对路径："))
			src.Key = ask(pr.t("私钥绝对路径："))
			if src.Cert == "" || src.Key == "" {
				fmt.Println(pr.t("请输入 SingGate 目录之外的证书和私钥绝对路径"))
				continue
			}
		case "2":
			if err := os.MkdirAll(paths.CertsNewDir, 0750); err != nil {
				return nil, "", err
			}
			pr.printf("证书目录已就绪：%s，请上传 fullchain.pem 和 privkey.pem", paths.CertsNewDir)
			if ask(pr.t("上传后按回车检测（q 取消）：")) == "q" {
				return nil, "", errors.New(pr.t("已取消"))
			}
			config.AutoDiscoverManualCert(paths.CertsNewDir)
		default:
			return nil, "", errors.New(pr.t("已取消"))
		}
		pair, err := config.ReadManual(paths, src, !src.External())
		if err != nil {
			fmt.Println(manualProblem(pr, err))
			continue
		}
		host, err := manualTarget(pr, pair, explicit, config.BaseDomain(st.Settings), st.Settings.ServerIP, true, reader)
		return pair, host, err
	}
}

// Change certificate and address while retaining existing node and subscription identities.
func cmdCert(paths config.Paths, pr printer, domainArg string) error {
	if !config.IsInstalled(paths) {
		return errors.New(pr.t("尚未安装，请先运行一键安装命令"))
	}
	unlock, lockErr := update.AcquireLock(paths)
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	if st.CustomActive() {
		return errors.New(pr.t("请先退出自定义服务端模式"))
	}
	if len(config.ComputePending(st)) > 0 {
		return errors.New(pr.t("面板存在未应用的草稿，请先在面板应用或丢弃后再更换证书"))
	}

	pr.printf("当前证书：%s（%s）", config.BaseDomain(st.Settings), certModeLabel(st.Settings.CertMode, pr))
	pr.printf("请选择新的证书方式：")
	pr.printf("  1) IP 证书（无需域名，TCP 80 或 443）")
	pr.printf("  2) 端口模式（单域名，需解析到本机并开放 TCP 80 或 443）")
	pr.printf("  3) Cloudflare DNS（DNS-01，支持泛域名，无需 80 端口）")
	pr.printf("  4) 手动证书（使用已有证书或上传文件）")

	var mode config.CertMode
	switch pr.prompt("请选择 [1-4]：") {
	case "1":
		mode = config.CertModeIP
	case "2":
		mode = config.CertModePort
	case "3":
		mode = config.CertModeDNS
	case "4":
		mode = config.CertModeManual
	default:
		return errors.New(pr.t("无效选项"))
	}

	target := config.NormalizeHost(domainArg)
	var pair *config.ManualPair
	var manualReader *bufio.Reader
	if mode == config.CertModeManual {
		manualReader = bufio.NewReader(os.Stdin)
		pair, target, err = chooseManual(paths, pr, st, target, manualReader)
		if err != nil {
			return err
		}
	} else if mode == config.CertModeIP {
		if target == "" {
			target = config.NormalizeHost(st.Settings.ServerIP)
			if target == "" {
				hi := config.GetHostInfo(st.Settings)
				if hi.IPv4 != "" {
					target = hi.IPv4
				} else if hi.IPv6 != "" {
					target = hi.IPv6
				}
			}
		}
		if target == "" {
			target = config.NormalizeHost(pr.prompt("请输入新的域名（或 IP）："))
		}
		if !config.IsIP(target) {
			return errors.New(pr.t("域名或 IP 格式无效"))
		}
	} else {
		if target == "" {
			target = config.NormalizeHost(pr.prompt("请输入新的域名（或 IP）："))
		}
		switch mode {
		case config.CertModePort:
			if strings.HasPrefix(target, "*.") {
				return errors.New(pr.t("泛域名 *.xxx 仅支持 Cloudflare DNS 或手动证书模式"))
			}
			if !config.IsValidDomain(target, false) {
				return errors.New(pr.t("域名或 IP 格式无效"))
			}
		case config.CertModeDNS:
			if config.IsIP(target) {
				return errors.New(pr.t("IP 地址无法使用 DNS-01 模式"))
			}
			if !config.IsValidDomain(target, true) {
				return errors.New(pr.t("域名或 IP 格式无效"))
			}
		case config.CertModeManual:
			if !config.IsIP(target) && !config.IsValidDomain(target, true) {
				return errors.New(pr.t("域名或 IP 格式无效"))
			}
		}
	}

	if strings.EqualFold(target, st.Settings.Domain) && mode == st.Settings.CertMode && mode != config.CertModeManual {
		pr.printf("当前无变更（域名与证书模式均未改变）")
		return nil
	}

	cfToken := ""
	if mode == config.CertModeDNS {
		if st.Settings.CFToken != "" && !strings.HasPrefix(strings.TrimSpace(st.Settings.CFToken), "v1.0-") {
			cfToken = strings.TrimSpace(pr.prompt("请输入 Cloudflare API Token（留空复用已保存的 Token）："))
			if cfToken == "" {
				cfToken = st.Settings.CFToken
			}
		} else {
			cfToken = strings.TrimSpace(pr.prompt("请输入 Cloudflare API Token："))
		}
		if !config.ValidateCFTokenFormat(cfToken) || strings.HasPrefix(cfToken, "v1.0-") {
			return errors.New(pr.t("需要提供有效的 Cloudflare API Token"))
		}
		pr.printf("正在验证 Cloudflare API Token…")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		errCode, errDetail := config.CheckCloudflareToken(ctx, cfToken, target)
		cancel()
		if errCode != "" {
			msg := errCode
			if errDetail != "" {
				msg += " (" + errDetail + ")"
			}
			return fmt.Errorf(pr.t("Cloudflare Token 校验失败：%s"), msg)
		}
	}

	if mode == config.CertModePort {
		if resolved, matched := config.CheckDNSPointsHere(target, st.Settings); !matched {
			resStr := strings.Join(resolved, ", ")
			if resStr == "" {
				resStr = "-"
			}
			return fmt.Errorf(pr.t("域名 %s 未解析到本机公网 IP（当前解析：%s）"), target, resStr)
		}
	}

	portFree := func(port int, protos []string) bool {
		return config.PortIsAvailable(port, protos) || config.QueryCoreStatus(paths).ListeningPorts[port]
	}
	validationPort, available := st.Settings.SelectValidationPort(mode, portFree)
	if !available {
		return errors.New(pr.t("TCP 80 和 443 均被占用，请使用域名和 DNS API"))
	}

	{
		pr.printf("将切换到：%s（%s）", target, certModeLabel(mode, pr))
		pr.printf("保留现有节点、密码和订阅令牌。换址后请在客户端更新订阅地址。")
		var ans string
		if manualReader != nil {
			fmt.Print(pr.t("确认继续？ [y/N]："))
			ans, _ = manualReader.ReadString('\n')
		} else {
			ans = pr.prompt("确认继续？ [y/N]：")
		}
		ans = strings.ToLower(strings.TrimSpace(ans))
		if !strings.HasPrefix(ans, "y") {
			pr.printf("已取消")
			return nil
		}
	}

	// Backup before touching anything
	oldCfg, oldCfgErr := os.ReadFile(paths.ConfigJSON)
	oldCrt := config.BackupCertFile(paths.ManualCertPath())
	oldKey := config.BackupCertFile(paths.ManualKeyPath())
	clusterPort := panel.ClusterInboundPort(paths)
	oldExpected := config.ExpectedCorePorts(st, clusterPort)
	rollback := func() {
		if pair != nil {
			_ = oldCrt.Restore(paths.ManualCertPath())
			_ = oldKey.Restore(paths.ManualKeyPath())
		}
		if oldCfgErr == nil {
			_ = config.AtomicWrite(paths.ConfigJSON, oldCfg, 0o640)
		} else if os.IsNotExist(oldCfgErr) {
			_ = os.Remove(paths.ConfigJSON)
		}
		_, _ = config.ReloadOrRestartCore(paths, oldExpected)
	}

	if pair != nil {
		if err := pair.Install(paths); err != nil {
			rollback()
			return err
		}
	}
	candSettings := st.Settings
	candSettings.CertMode = mode
	candSettings.ManualSource = config.ManualSource{}
	if pair != nil {
		candSettings.ManualSource = pair.Source
	}
	candSettings.ACMETLSALPN = validationPort == 443
	candSettings.Domain = target
	if mode == config.CertModeIP {
		candSettings.ServerIP = target
	}
	if mode == config.CertModeDNS {
		candSettings.CFToken = cfToken
	}

	if pair == nil {
		pr.printf("正在签发/验证新证书（最多等待 120 秒）…")
	}
	tmpCfg := paths.ConfigJSON + ".new"
	// A parsed manual pair needs only the final validated reload.
	if pair == nil {
		probeCfg, err := panel.CompileLiveServerACME(paths, st, candSettings)
		if err != nil {
			rollback()
			return err
		}

		if err := config.AtomicWrite(tmpCfg, probeCfg, 0o640); err != nil {
			rollback()
			return err
		}
		if out, err := config.ValidateConfigFile(paths, tmpCfg); err != nil {
			_ = os.Remove(tmpCfg)
			rollback()
			return fmt.Errorf(pr.t("新证书获取失败，已自动回滚原配置：%s"), out)
		}
		if err := os.Rename(tmpCfg, paths.ConfigJSON); err != nil {
			_ = os.Remove(tmpCfg)
			rollback()
			return err
		}
		if mode == config.CertModeIP || mode == config.CertModePort {
			config.OpenFirewall([]string{fmt.Sprintf("%d/tcp", validationPort)})
		}
		expectedLive := config.ExpectedCorePorts(st, clusterPort)
		if out, err := config.ReloadOrRestartCore(paths, expectedLive); err != nil {
			rollback()
			return fmt.Errorf(pr.t("新证书获取失败，已自动回滚原配置：%s"), out)
		}

		if mode != config.CertModeManual {
			if _, logOut, err := config.WaitForACMECert(paths, candSettings, 120*time.Second); err != nil {
				rollback()
				detail := logOut
				if detail == "" {
					detail = err.Error()
				}
				if cfToken != "" {
					detail = strings.ReplaceAll(detail, cfToken, "***")
				}
				config.SaveCertFailure(paths, mode, config.ClassifyCertFailure(detail, mode), detail)
				return fmt.Errorf(pr.t("新证书获取失败，已自动回滚原配置：%s"), detail)
			}
		}

	}

	// Only the address changes. Preserve the existing node identities and token.
	auth, err := config.LoadPanelAuth(paths)
	if err != nil {
		rollback()
		return err
	}
	oldHost := config.BaseDomain(st.Settings)
	st.Settings = candSettings
	st.Settings.ListenAddr = config.ResolveListenAddr(st.Settings)
	if err := config.RefreshOpenVPNCertsForHost(&st, oldHost, config.BaseDomain(st.Settings)); err != nil {
		rollback()
		return err
	}

	finalCfg, err := panel.CompileLiveServer(paths, st, st.Settings)
	if err != nil {
		rollback()
		return err
	}
	if err := config.AtomicWrite(tmpCfg, finalCfg, 0o640); err != nil {
		rollback()
		return err
	}
	if out, err := config.ValidateConfigFile(paths, tmpCfg); err != nil {
		_ = os.Remove(tmpCfg)
		rollback()
		return fmt.Errorf("%s\n%s", pr.t("配置校验未通过，未重启："), out)
	}
	if err := os.Rename(tmpCfg, paths.ConfigJSON); err != nil {
		_ = os.Remove(tmpCfg)
		rollback()
		return err
	}

	config.OpenFirewall(config.CollectFirewallSpecs(st.Settings, st.Live))
	if out, err := config.ReloadOrRestartCore(paths, config.ExpectedCorePorts(st, clusterPort)); err != nil {
		rollback()
		return fmt.Errorf("%s %s", pr.t("重启失败："), out)
	}
	if err := config.SaveState(paths, st); err != nil {
		rollback()
		return err
	}
	if clientRaw, err := config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, st.ImportedNodes...); err == nil {
		_ = os.MkdirAll(paths.ClientDir, 0o700)
		_ = config.AtomicWrite(filepath.Join(paths.ClientDir, "singbox.json"), clientRaw, 0o600)
	}
	if clashRaw, err := config.CompileClientClashConfig(st.Settings, st.Live, st.ImportedNodes...); err == nil {
		_ = os.MkdirAll(paths.ClientDir, 0o700)
		_ = config.AtomicWrite(filepath.Join(paths.ClientDir, "clash.yaml"), clashRaw, 0o600)
	}
	if pair != nil && pair.Staged {
		_ = os.RemoveAll(paths.CertsNewDir)
	}
	_ = os.Remove(filepath.Join(paths.Root, "cert-renewal.json"))
	config.ClearCertFailure(paths)
	restartPanelIfRunning()

	pr.printf("证书切换完成！")
	pr.printf("新面板地址：%s（密码与端口保持不变）", config.PanelBaseURL(st.Settings))
	pr.printf("新订阅链接：%s", config.SubscriptionURL(st.Settings, auth.SubToken))
	return nil
}

// cmdVerify runs post-install checks mirroring ClashGate verify():
// core active, node port listening, panel HTTPS /healthz 200, valid sub 200, wrong token 404.
func cmdVerify(paths config.Paths) error {
	st, err := config.LoadState(paths)
	if err != nil {
		return err
	}
	auth, err := config.LoadPanelAuth(paths)
	if err != nil {
		return err
	}

	if runtime.GOOS == "linux" {
		var verifyErr error
		for attempt := 0; attempt < 5; attempt++ {
			verifyErr = nil
			coreSt := config.QueryCoreStatus(paths)
			if coreSt.Active != "active" {
				verifyErr = fmt.Errorf("%s is not active (%s)", config.CoreService, coreSt.Active)
			} else {
				for _, n := range st.Live {
					if n.Port <= 0 {
						continue
					}
					if !coreSt.ListeningPorts[n.Port] {
						verifyErr = fmt.Errorf("inbound %s is not listening on port %d", n.Name, n.Port)
						break
					}
				}
			}
			if verifyErr == nil {
				break
			}
			if attempt < 4 {
				time.Sleep(500 * time.Millisecond)
			}
		}
		if verifyErr != nil {
			return verifyErr
		}
	}

	// Dial panel over loopback TLS (skip verify only on loopback healthcheck during staging/IP tests).
	host := config.BaseDomain(st.Settings)
	lo := "127.0.0.1"
	if strings.Contains(st.Settings.ServerIP, ":") || strings.Contains(host, ":") {
		lo = "::1"
	}
	targetAddr := net.JoinHostPort(lo, fmt.Sprintf("%d", st.Settings.PanelPort))
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				ServerName:         host,
				InsecureSkipVerify: true, // loopback install probe only; never emitted to client configs
			},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, targetAddr)
			},
		},
	}

	baseURL := config.PanelBaseURL(st.Settings)
	var healthOK bool
	for i := 0; i < 10; i++ {
		resp, err := client.Get(baseURL + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				healthOK = true
				break
			}
		}
		time.Sleep(1 * time.Second)
	}
	if !healthOK {
		return fmt.Errorf("panel did not answer HTTPS /healthz on port %d", st.Settings.PanelPort)
	}

	resp, err := client.Get(config.SubscriptionURL(st.Settings, auth.SubToken))
	if err != nil {
		return fmt.Errorf("subscription check failed: %w", err)
	}
	subBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(subBody), `"outbounds"`) {
		return fmt.Errorf("subscription did not return a valid singbox config (status %d)", resp.StatusCode)
	}

	badResp, err := client.Get(baseURL + "/sub/wrongtoken0000000000000000/singbox.json")
	if err != nil {
		return fmt.Errorf("wrong-token check failed: %w", err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("subscription did not reject wrong token (status %d)", badResp.StatusCode)
	}
	return nil
}

func systemdActive(svc string) string {
	if runtime.GOOS != "linux" {
		return "unknown"
	}
	out, _ := exec.Command("systemctl", "is-active", svc).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "unknown"
	}
	return s
}

func restartPanelIfRunning() {
	if runtime.GOOS != "linux" {
		return
	}
	_ = exec.Command("systemctl", "restart", config.PanelService).Run()
}

func formatSvcState(act string, pr printer) string {
	switch act {
	case "active":
		return pr.t("运行中")
	case "inactive":
		return pr.t("已停止")
	case "failed":
		return pr.t("失败")
	default:
		return pr.t("未知")
	}
}

func certModeLabel(m config.CertMode, pr printer) string {
	switch m {
	case config.CertModeIP:
		return pr.t("IP 证书")
	case config.CertModePort:
		return pr.t("端口模式")
	case config.CertModeDNS:
		return pr.t("Cloudflare DNS")
	case config.CertModeManual:
		return pr.t("手动证书")
	default:
		return string(m)
	}
}

func offerCertRepair(paths config.Paths, pr printer) {
	st, err := config.LoadState(paths)
	if err != nil {
		return
	}
	info := config.InspectCert(paths, st.Settings)
	if info.Valid {
		return
	}
	if info.NotAfter > 0 && info.NotAfter <= time.Now().Unix() {
		pr.printf("HTTPS 证书已过期，面板可能无法正常访问。")
	} else {
		pr.printf("未找到有效的 HTTPS 证书。")
	}
	if st.Settings.ValidationPort() != 0 && !config.PortIsAvailable(80, []string{"tcp"}) && !config.PortIsAvailable(443, []string{"tcp"}) {
		listeners := config.QueryCoreStatus(paths).ListeningPorts
		if !listeners[80] && !listeners[443] {
			pr.printf("TCP 80 和 443 均被占用，请使用域名和 DNS API")
		}
	}
	pr.printf("1. 自动修复证书（推荐）\n2. 更换证书模式\n3. 稍后处理")
	var repairErr error
	switch pr.prompt("请选择 [1-3]：") {
	case "1":
		repairErr = cmdCertRepair(paths, pr)
	case "2":
		repairErr = cmdCert(paths, pr, "")
	}
	if repairErr != nil {
		fmt.Println(repairErr)
	}
}

func cmdCertRepair(paths config.Paths, pr printer) error {
	pr.printf("正在签发/验证新证书（最多等待 120 秒）…")
	err := panel.RepairCertificate(paths, panel.DefaultCoreOps(), false)
	switch {
	case errors.Is(err, panel.ErrValidationPortsBusy):
		return errors.New(pr.t("TCP 80 和 443 均被占用，请使用域名和 DNS API"))
	case errors.Is(err, panel.ErrExternalCertificate):
		return errors.New(pr.t("请更新手动证书或自定义配置后重启服务。"))
	case err != nil:
		return fmt.Errorf("%s %w", pr.t("修复失败，请运行 singgate log 查看原因。"), err)
	}
	if err := exec.Command("systemctl", "restart", config.PanelService).Run(); err != nil {
		return fmt.Errorf("systemctl restart singgate: %w", err)
	}
	pr.printf("证书校验通过，请重新打开面板。")
	return nil
}
