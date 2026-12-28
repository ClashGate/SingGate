package cli

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/panel"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

// Run dispatches CLI subcommands or opens the interactive menu when called with no arguments.
func Run(args []string, distFS fs.FS) error {
	paths := config.DefaultPaths()
	savedLang := ""
	if st, err := config.LoadState(paths); err == nil {
		savedLang = st.Settings.Lang
	}
	pr := printer{lang: detectLang(savedLang)}

	if len(args) == 0 {
		return runMenu(paths, pr)
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]

	switch sub {
	case "serve":
		return cmdServe(paths, distFS, rest)
	case "install-init":
		return cmdInstallInit(paths, rest)
	case "wait-cert":
		return cmdWaitCert(paths, rest)
	case "verify-cert":
		return cmdVerifyCert(paths, rest)
	case "verify":
		return cmdVerify(paths)
	case "status":
		return cmdStatus(paths, pr)
	case "info":
		return cmdInfo(paths, pr)
	case "sub":
		return cmdSub(paths, pr)
	case "reset-sub":
		return cmdResetSub(paths, pr, false)
	case "reset-password":
		return cmdResetPassword(paths, pr, false)
	case "restart":
		return cmdRestart(paths, pr)
	case "log":
		return cmdLog()
	case "switch-channel":
		if len(rest) != 1 || !config.IsInstalled(paths) {
			return fmt.Errorf("usage: singgate switch-channel stable|test")
		}
		return update.SwitchChannel(paths, rest[0])
	case "update":
		return cmdUpdate(paths, pr)
	case "update-finish":
		return cmdUpdateFinish(paths, pr, rest)
	case "cert-repair":
		return cmdCertRepair(paths, pr)
	case "cert":
		arg := ""
		if len(rest) > 0 {
			arg = rest[0]
		}
		return cmdCert(paths, pr, arg)
	case "uninstall":
		yes := len(rest) > 0 && (rest[0] == "-y" || rest[0] == "--yes")
		return cmdUninstall(paths, pr, yes)
	case "lang":
		arg := ""
		if len(rest) > 0 {
			arg = rest[0]
		}
		return cmdLang(paths, pr, arg)
	case "version", "-v", "--version":
		fmt.Printf("SingGate v%s\n", version.Running)
		return nil
	case "help", "-h", "--help":
		printUsage(pr)
		return nil
	default:
		printUsage(pr)
		return fmt.Errorf("unknown command: %s", sub)
	}
}

func cmdServe(paths config.Paths, distFS fs.FS, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := fs.String("listen", "", "override listen address (host:port)")
	preview := fs.Bool("preview", false, "run plain HTTP preview server for local UI development")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *preview {
		return runPreviewServer(distFS, *listen)
	}

	if err := config.PrepareServerRuleSets(paths); err != nil {
		log.Printf("could not prepare bundled rule sets: %v", err)
	}
	if changed, err := ensureRuntimeAPIState(paths); err != nil {
		log.Printf("runtime API migration skipped: %v", err)
	} else if changed {
		if updated, err := config.LoadState(paths); err == nil {
			if _, err := config.ReloadOrRestartCore(paths, coreExpectedPorts(paths, updated)); err != nil {
				log.Printf("runtime API core reload failed: %v", err)
			}
		}
	}

	st, err := config.LoadState(paths)
	if err != nil {
		return fmt.Errorf("load state.json: %w", err)
	}
	port := st.Settings.PanelPort
	if port <= 0 {
		if auth, err := config.LoadPanelAuth(paths); err == nil && auth.PanelPort > 0 {
			port = auth.PanelPort
		} else {
			port = 8443
		}
	}
	addr := *listen
	if addr == "" {
		bindHost := config.ResolveListenAddr(st.Settings)
		if bindHost == "::" {
			addr = fmt.Sprintf("[::]:%d", port)
		} else {
			addr = fmt.Sprintf("0.0.0.0:%d", port)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	config.EnsureCoreReadCapability()
	srv := panel.NewServer(paths, distFS, true, nil)
	return srv.ListenAndServe(ctx, addr)
}

// runPreviewServer runs a self-contained local HTTP preview with sample state for UI inspection.
func runPreviewServer(distFS fs.FS, listen string) error {
	if listen == "" {
		listen = "127.0.0.1:18443"
	}
	tmpRoot, err := os.MkdirTemp("", "singgate-preview-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpRoot)

	p := config.NewPaths(tmpRoot)
	pwHash, _ := config.HashPassword("preview123")
	_ = config.SavePanelAuth(p, config.PanelAuth{
		Username:     "admin",
		PasswordHash: pwHash,
		SubToken:     "previewtoken0123456789abcdef0123456789abcdef0123",
		PanelPort:    18443,
	})

	hy2 := config.Inbound{
		ID:       "112233445566",
		Kind:     config.ProtoHysteria2,
		Name:     "Hysteria2",
		Port:     24443,
		Password: "demo-hy2-password-token",
	}
	tuic := config.Inbound{
		ID:                "223344556677",
		Kind:              config.ProtoTUIC,
		Name:              "TUIC-Tokyo",
		Port:              24444,
		UUID:              "550e8400-e29b-41d4-a716-446655440000",
		Password:          "demo-tuic-password-token",
		CongestionControl: "bbr",
	}
	anytls := config.Inbound{
		ID:                "334455667788",
		Kind:              config.ProtoAnyTLS,
		Name:              "AnyTLS-Edge",
		Port:              24445,
		Password:          "demo-anytls-password-token",
		PaddingScheme:     config.RandomAnyTLSPadding(),
		ClientFingerprint: "chrome",
	}
	naive := config.Inbound{
		ID:       "445566778899",
		Kind:     config.ProtoNaive,
		Name:     "Naive-Secure",
		Port:     24446,
		Username: "demo-user",
		Password: "demo-naive-password-token",
	}

	st := config.State{
		SchemaVersion: 1,
		Settings: config.Settings{
			CertMode:  config.CertModeIP,
			Domain:    "203.0.113.42",
			ServerIP:  "203.0.113.42",
			TLSEnv:    config.TLSProduction,
			PanelPort: 18443,
			Lang:      "zh",
		},
		Inbounds: []config.Inbound{hy2, tuic, naive, anytls},
		Live:     []config.Inbound{hy2, tuic, naive},
	}
	st.Routing = config.DefaultServerRouting(st.Settings.Lang)
	st.LiveRouting = st.Routing.Clone()
	if err := config.PrepareServerRuleSets(p); err != nil {
		log.Printf("could not prepare bundled rule sets: %v", err)
	}
	// The editor checks the on-disk baseline against applied nodes, not drafts.
	if _, err := config.EnsureRuntimeAPI(&st, func(int, []string) bool { return true }); err != nil {
		return err
	}
	if err := config.SaveState(p, st); err != nil {
		return err
	}
	raw, err := config.CompileRoutedServer(p, st.Settings, st.Live, st.LiveSources, st.LiveRouting)
	if err != nil {
		return err
	}
	if err := config.AtomicWrite(p.ConfigJSON, raw, 0640); err != nil {
		return err
	}
	_ = config.SaveTraffic(p, config.TrafficStore{
		TotalUp:   1842319872,
		TotalDown: 14923411200,
		ByNode: map[string]config.NodeTraffic{
			"Hysteria2":  {Up: 1200000000, Down: 9800000000},
			"TUIC-Tokyo": {Up: 642319872, Down: 5123411200},
		},
	})

	uptime := int64(3*86400 + 7*3600 + 24*60)
	ops := &panel.CoreOps{
		PortIsAvailable: func(int, []string) bool { return true },
		ValidateConfig:  func(config.Paths, string) (string, error) { return "", nil },
		ReloadCore:      func(config.Paths, []int) (string, error) { return "", nil },
		RestartCore:     func() (string, error) { return "", nil },
		OpenFirewall:    func([]string) {},
		// The preview never touches GitHub or the real core.
		UpdateCore: func(config.Paths, sync.Locker) (update.CoreResult, error) {
			return update.CoreResult{From: "1.14.10", To: "1.14.10"}, nil
		},
		CheckCoreLatest:  func() (string, error) { return "1.14.10", nil },
		CheckPanelLatest: func() (string, error) { return version.Running, nil },
		StartChannel:     func(config.Paths, string) error { return fmt.Errorf("preview mode does not upgrade") },
		StartUpgrade: func(config.Paths) error {
			return fmt.Errorf("preview mode does not upgrade")
		},
		QueryCoreStatus: func(config.Paths) config.CoreRuntimeStatus {
			return config.CoreRuntimeStatus{
				Active:         "active",
				Version:        "1.14.10",
				UptimeS:        &uptime,
				ListeningPorts: map[int]bool{24443: true, 24444: true, 24445: true},
			}
		},
		GetHostInfo: func(config.Settings) config.HostInfo {
			return config.HostInfo{
				IPv4:       "203.0.113.42",
				IPv6:       "2001:db8::42",
				IPStack:    "dual",
				OSName:     "Debian GNU/Linux 12 (bookworm)",
				Hostname:   "tokyo-edge-01",
				SysUptimeS: 14*86400 + 5*3600 + 18*60,
			}
		},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := panel.NewServer(p, distFS, false, ops)
	return srv.ListenAndServe(ctx, listen)
}

func runMenu(paths config.Paths, pr printer) error {
	offerCertRepair(paths, pr)
	for {
		fmt.Println()
		if pr.lang == "en" {
			fmt.Printf("SingGate v%s\n", version.Running)
			fmt.Println("  1) Status")
			fmt.Println("  2) Node info & links")
			fmt.Println("  3) Show subscription URL")
			fmt.Println("  4) Rotate subscription URL")
			fmt.Println("  5) Reset panel password")
			fmt.Println("  6) Restart singbox core")
			fmt.Println("  7) View recent logs")
			fmt.Println("  8) Update core & panel")
			fmt.Println("  9) Switch language (zh / en)")
			fmt.Println("  c) Change certificate (cert)")
			fmt.Println("  u) Uninstall")
			fmt.Println("  0) Exit")
		} else {
			fmt.Printf("SingGate v%s 管理菜单\n", version.Running)
			fmt.Println("  1) 查看运行状态 (status)")
			fmt.Println("  2) 查看节点配置 (info)")
			fmt.Println("  3) 查看订阅链接 (sub)")
			fmt.Println("  4) 更换订阅链接 (reset-sub)")
			fmt.Println("  5) 重置面板密码 (reset-password)")
			fmt.Println("  6) 重启内核 (restart)")
			fmt.Println("  7) 查看最近日志 (log)")
			fmt.Println("  8) 更新内核与面板 (update)")
			fmt.Println("  9) 切换语言 (lang)")
			fmt.Println("  c) 更换证书 (cert)")
			fmt.Println("  u) 卸载 (uninstall)")
			fmt.Println("  0) 退出")
		}
		choice := strings.ToLower(pr.prompt("请输入选项编号："))
		var err error
		switch choice {
		case "0", "q", "":
			return nil
		case "1":
			err = cmdStatus(paths, pr)
		case "2":
			err = cmdInfo(paths, pr)
		case "3":
			err = cmdSub(paths, pr)
		case "4":
			err = cmdResetSub(paths, pr, true)
		case "5":
			err = cmdResetPassword(paths, pr, true)
		case "6":
			err = cmdRestart(paths, pr)
		case "7":
			err = cmdLog()
		case "8":
			err = cmdUpdate(paths, pr)
		case "9":
			err = cmdLang(paths, pr, "")
			if st, lerr := config.LoadState(paths); lerr == nil {
				pr = printer{lang: detectLang(st.Settings.Lang)}
			}
		case "c":
			err = cmdCert(paths, pr, "")
		case "u":
			err = cmdUninstall(paths, pr, false)
			if err == nil && !config.IsInstalled(paths) {
				return nil
			}
		default:
			pr.printf("无效选项")
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		_ = pr.prompt("按回车返回菜单…")
	}
}

func printUsage(pr printer) {
	if pr.lang == "en" {
		fmt.Printf(`SingGate (singgate) - singbox proxy server manager (v%s)

Usage: singgate [subcommand]
  (no argument)     open the interactive menu
  status            show status (services, ports, certificate)
  info              show live node links, panel address, and subscription URL
  sub               show the singbox subscription URL
  reset-sub         rotate the subscription URL (old link stops working immediately)
  reset-password    reset the panel password (random)
  restart           validate config and restart the singbox core
  log               show recent service logs
  cert-repair       repair the current certificate
  cert [domain]     switch certificate mode or change domain / IP
  update            update singbox core and SingGate panel
  switch-channel stable|test  switch both components immediately
  lang [zh|en]      switch and save the CLI language
  uninstall         uninstall SingGate (firewall rules untouched)
  help              show this help
`, version.Running)
		return
	}
	fmt.Printf(`SingGate (singgate) —— singbox 代理服务端管理命令 (v%s)

用法：singgate [子命令]
  （不带参数）       打开交互菜单
  status            查看运行状态（服务、端口、证书）
  info              查看节点分享链接、面板地址与订阅链接
  sub               查看 singbox 订阅链接
  reset-sub         更换订阅链接，旧链接立即失效
  reset-password    重置面板密码（随机生成）
  restart           校验配置并重启 singbox 内核
  log               查看最近服务日志
  cert-repair       修复当前证书
  cert [domain]     切换证书模式或更换域名 / IP
  update            更新 singbox 内核与 SingGate 面板
  switch-channel stable|test  立即切换面板与内核的更新通道
  lang [zh|en]      切换并保存命令行语言
  uninstall         卸载 SingGate（不修改防火墙规则）
  help              显示本帮助
`, version.Running)
}
