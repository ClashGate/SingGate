package panel

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

type deployTaskState struct {
	running   bool
	done      bool
	ok        bool
	host      string
	log       string
	errMsg    string
	startedAt time.Time
	owner     string
	panelURL  string
	password  string
	joining   bool
	pending   int
	expires   time.Time
}

var sshUserRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
var sshHostRe = regexp.MustCompile(`^[A-Za-z0-9.:-]{1,253}$`)

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// POST /api/cluster/deploy: SSH into a remote Linux VPS (TOFU host keys) and run install.sh.
func (s *Server) handleClusterDeploy(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var req struct {
		Host       string `json:"host"`
		Port       int    `json:"port"`
		User       string `json:"user"`
		AuthMode   string `json:"auth_mode"` // "password" or "key"
		Password   string `json:"password"`
		PrivateKey string `json:"private_key"`
		CertMode   string `json:"cert_mode"` // "ip", "port", "dns"
		Domain     string `json:"domain"`
		CFToken    string `json:"cf_token"`
		PanelPort  int    `json:"panel_port"`
	}
	if status, code := s.decodeJSONBody(r, &req); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	req.Host = strings.TrimSpace(req.Host)
	req.User = strings.TrimSpace(req.User)
	if req.User == "" {
		req.User = "root"
	}
	if req.Port == 0 {
		req.Port = 22
	}
	if req.CertMode == "" {
		req.CertMode = "ip"
	}
	if strings.HasPrefix(req.User, "-") || !sshHostRe.MatchString(req.Host) || !sshUserRe.MatchString(req.User) || req.Port < 1 || req.Port > 65535 {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeBadRequest})
		return
	}
	if req.AuthMode != "password" && req.AuthMode != "key" {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeBadRequest})
		return
	}
	if (req.AuthMode == "password" && req.Password == "") || (req.AuthMode == "key" && strings.TrimSpace(req.PrivateKey) == "") {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeBadRequest})
		return
	}
	if (req.CertMode != "ip" && req.CertMode != "port" && req.CertMode != "dns") ||
		(req.CertMode != "ip" && !config.IsValidDomain(strings.TrimSpace(req.Domain), req.CertMode == "dns")) ||
		(req.CertMode == "dns" && (strings.TrimSpace(req.CFToken) == "" || strings.ContainsAny(req.CFToken, "\r\n"))) {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeBadRequest})
		return
	}

	s.deployMu.Lock()
	if s.deployTask.running {
		s.deployMu.Unlock()
		s.writeJSON(w, r, http.StatusConflict, map[string]any{"ok": false, "running": true})
		return
	}
	s.deployTask = deployTaskState{owner: sess.CSRF, running: true, host: req.Host, startedAt: time.Now()}
	s.deployMu.Unlock()

	go s.runSSHDeploy(req.Host, req.Port, req.User, req.AuthMode, req.Password, req.PrivateKey, req.CertMode, strings.TrimSpace(req.Domain), strings.TrimSpace(req.CFToken), req.PanelPort)
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "running": true})
}

func (s *Server) runSSHDeploy(host string, port int, user, authMode, password, privateKey, certMode, domain, cfToken string, panelPort int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var args []string
	args = append(args,
		"-p", strconv.Itoa(port),
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=15",
		"-o", "ServerAliveInterval=15",
	)
	env := append([]string(nil), os.Environ()...)

	if authMode == "key" {
		keyFile, err := os.CreateTemp("", "sg-ssh-key-*")
		if err != nil {
			s.finishDeploy(false, "", err.Error())
			return
		}
		keyPath := keyFile.Name()
		defer os.Remove(keyPath)
		_ = keyFile.Chmod(0o600)
		_, _ = keyFile.WriteString(strings.TrimSpace(privateKey) + "\n")
		_ = keyFile.Close()
		args = append(args, "-i", keyPath, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes")
	} else {
		askpass, err := os.CreateTemp("", "sg-askpass-*")
		if err != nil {
			s.finishDeploy(false, "", err.Error())
			return
		}
		askPath := askpass.Name()
		defer os.Remove(askPath)
		_, _ = askpass.WriteString("#!/bin/sh\nprintf '%s\\n' \"$SG_SSH_PW\"\n")
		_ = askpass.Chmod(0o700)
		_ = askpass.Close()
		env = append(env, "SSH_ASKPASS="+askPath, "SSH_ASKPASS_REQUIRE=force", "DISPLAY=none", "SG_SSH_PW="+password)
		args = append(args, "-o", "PubkeyAuthentication=no", "-o", "PreferredAuthentications=password,keyboard-interactive")
	}

	var installFlags []string
	installFlags = append(installFlags, "--cert-mode", shellQuote(certMode))
	addr, addrErr := netip.ParseAddr(strings.Trim(host, "[]"))
	if (certMode != "ip" && domain != "") || (certMode == "ip" && addrErr == nil && addr.Is6() && domain != "") {
		installFlags = append(installFlags, "--domain", shellQuote(domain))
	} else if certMode == "ip" && addrErr == nil && addr.Is6() {
		installFlags = append(installFlags, "--domain", shellQuote(addr.String()))
	}
	if panelPort >= 1 && panelPort <= 65535 {
		installFlags = append(installFlags, "--panel-port", strconv.Itoa(panelPort))
	}
	// Use the same published release as the README. Propagate curl failures
	// even when the shell on the receiving end of the pipe gets empty input.
	innerScript := "curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install.sh | SG_DEPLOY_RESULT=1 bash -s -- " + strings.Join(installFlags, " ")
	if cfToken != "" {
		// Pass Cloudflare token via stdin/env instead of remote argv.
		innerScript = "IFS= read -r SG_CF_TOKEN && export SG_CF_TOKEN && " + innerScript
	}
	runner := "bash -o pipefail -c " + shellQuote(innerScript)
	if user != "root" {
		runner = "sudo -n " + runner
	}
	remoteCmd := runner

	args = append(args, fmt.Sprintf("%s@%s", user, host), remoteCmd)
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.Env = env
	if cfToken != "" {
		cmd.Stdin = strings.NewReader(cfToken + "\n")
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()

	logText := out.String()
	origin, panelPassword, logText := deploymentResult(logText)

	for _, secret := range []string{password, cfToken} {
		if secret != "" {
			logText = strings.ReplaceAll(logText, secret, "***")
		}
	}
	if len(logText) > 8192 {
		logText = logText[len(logText)-8192:]
	}
	if err != nil {
		reason := err.Error()
		if strings.Contains(logText, "SG_ACME_PORTS_BUSY\n") {
			reason = "cert_ports_busy"
			logText = strings.ReplaceAll(logText, "SG_ACME_PORTS_BUSY\n", "")
		}
		s.finishDeploy(false, logText, reason)
		return
	}
	if origin == "" || panelPassword == "" {
		s.finishDeploy(false, logText, "deploy_result_missing")
		return
	}
	s.completeDeployment(host, certMode, domain, origin, panelPassword, logText)
}

var terminalColor = regexp.MustCompile(`\x1b\[[0-9;]*m`)
var panelCredentials = regexp.MustCompile(`(?m)^SG_PANEL_RESULT (https://\S+) ([A-Za-z0-9_-]{16})$`)
var stableCredentials = regexp.MustCompile(`(?m)^(?:管理面板：|Panel URL:) (https://\S+)\n(?:用户名：|Username:) admin\n(?:密码：|Password:) ([A-Za-z0-9_-]{16})(?:（仅显示一次）| \(shown once\))$`)

// The stable v0.46 installer prints a localized summary. Newer installers
// return a dedicated result line. Neither belongs in the shared task log.
func deploymentResult(output string) (string, string, string) {
	clean := terminalColor.ReplaceAllString(strings.ReplaceAll(output, "\r\n", "\n"), "")
	match := panelCredentials.FindStringSubmatch(clean)
	if match == nil {
		match = stableCredentials.FindStringSubmatch(clean)
	}
	for _, prefix := range []string{"SG_PANEL_RESULT ", "管理面板：", "Panel URL:", "密码：", "Password:", "订阅链接：", "Subscription:"} {
		if i := strings.Index(clean, prefix); i >= 0 {
			clean = clean[:i]
		}
	}
	if match == nil {
		return "", "", clean
	}
	origin, err := peerOrigin(match[1])
	if err != nil {
		return "", "", clean
	}
	return origin, match[2], clean
}

func (s *Server) completeDeployment(host, mode, domain, origin, password, logText string) {
	s.deployMu.Lock()
	s.deployTask.panelURL = origin
	s.deployTask.password = password
	s.deployTask.joining = true
	s.deployMu.Unlock()

	// Only initiate a trust relationship with the requested target.
	u, _ := url.Parse(origin)
	expected := strings.TrimPrefix(domain, "*.")
	if mode == "ip" {
		expected = host
		if ip, err := netip.ParseAddr(host); err == nil {
			expected = ip.Unmap().String()
		} else {
			// SSH may use a DNS name while the IP certificate uses its public IP.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			for _, ip := range ips {
				if ip.Unmap().String() == u.Hostname() {
					expected = u.Hostname()
					break
				}
			}
		}
	}
	if !strings.EqualFold(u.Hostname(), expected) || !s.httpsMode {
		s.finishDeploy(false, logText, "deploy_join_failed")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pending, err := s.addPanel(ctx, origin, password)
	if err != nil {
		s.finishDeploy(false, logText, "deploy_join_failed")
		return
	}
	s.deployMu.Lock()
	s.deployTask.pending = pending
	s.deployMu.Unlock()
	s.finishDeploy(true, logText, "")
}

func (s *Server) finishDeploy(ok bool, logText, errMsg string) {
	s.deployMu.Lock()
	s.deployTask.running = false
	s.deployTask.joining = false
	s.deployTask.expires = time.Now().Add(15 * time.Minute)
	taskStart := s.deployTask.startedAt
	time.AfterFunc(15*time.Minute, func() {
		s.deployMu.Lock()
		defer s.deployMu.Unlock()
		if s.deployTask.startedAt == taskStart {
			s.deployTask.password = ""
			s.deployTask.log = ""
		}
	})
	s.deployTask.done = true
	s.deployTask.ok = ok
	s.deployTask.log = logText
	s.deployTask.errMsg = errMsg
	s.deployMu.Unlock()
}

// GET /api/cluster/deploy-task
func (s *Server) handleClusterDeployTask(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.deployMu.Lock()
	t := s.deployTask
	s.deployMu.Unlock()
	if !t.done || t.owner == "" || t.owner != sess.CSRF || time.Now().After(t.expires) {
		t.password = ""
		t.log = ""
	}
	elapsed := 0
	if !t.startedAt.IsZero() {
		elapsed = int(time.Since(t.startedAt).Seconds())
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok":             t.ok,
		"running":        t.running,
		"done":           t.done,
		"host":           t.host,
		"elapsed":        elapsed,
		"joining":        t.joining,
		"panel_url":      t.panelURL,
		"panel_password": t.password,
		"pending_mesh":   t.pending,
		"remaining":      max(0, time.Until(t.expires).Milliseconds()),
		"log":            t.log,
		"error":          t.errMsg,
	})
}
