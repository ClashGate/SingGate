package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

// Run only the native ACME provider, under the core account. An empty
// certificate store forces a fresh order. Reuse the existing ACME account.
// The service deadline precedes CertMagic's first one-minute retry.
func issueRenewal(p config.Paths, s config.Settings, old config.CertInfo) ([]byte, []byte, string) {
	fail := func(code string) ([]byte, []byte, string) { return nil, nil, code }
	account, err := user.Lookup(config.CoreUser)
	if err != nil {
		return fail(CodeRenewApply)
	}
	uid, e := strconv.Atoi(account.Uid)
	gid, g := strconv.Atoi(account.Gid)
	if e != nil || g != nil || uid <= 0 {
		return fail(CodeRenewApply)
	}
	dir, err := os.MkdirTemp(p.Root, "renew-job-")
	if err != nil {
		return fail(CodeRenewApply)
	}
	defer os.RemoveAll(dir)
	work := p
	work.Root = dir
	work.ACMEDir = filepath.Join(dir, "data")
	if os.Mkdir(work.ACMEDir, 0700) != nil || os.Symlink(filepath.Join(p.ACMEDir, "acme"), filepath.Join(work.ACMEDir, "acme")) != nil || os.Chown(work.ACMEDir, uid, gid) != nil || os.Chown(dir, 0, gid) != nil || os.Chmod(dir, 0750) != nil {
		return fail(CodeRenewApply)
	}
	cfg := filepath.Join(dir, "worker.json")
	raw, err := json.Marshal(map[string]any{"certificate_providers": []any{config.ACMEProvider(work, s)}, "log": map[string]any{"level": "warn"}})
	if err != nil || config.AtomicWrite(cfg, raw, 0640) != nil {
		return fail(CodeRenewApply)
	}
	unit := "singgate-" + filepath.Base(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemd-run", "--quiet", "--wait", "--pipe", "--collect", "--unit="+unit,
		"-p", "User="+config.CoreUser, "-p", "Group="+config.CoreGroup, "-p", "NoNewPrivileges=yes",
		"-p", "AmbientCapabilities=CAP_NET_BIND_SERVICE", "-p", "RuntimeMaxSec=55s", "-p", "TimeoutStopSec=3s",
		p.CoreBin, "run", "-c", cfg)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		return fail(CodeRenewApply)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() {
		select {
		case <-done:
			return
		default:
		}
		stop, finish := context.WithTimeout(context.Background(), 6*time.Second)
		defer finish()
		_ = exec.CommandContext(stop, "systemctl", "stop", unit).Run()
		cancel()
		<-done
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	start := time.Now()
	for {
		ended := false
		select {
		case <-tick.C:
		case <-done:
			ended = true
		case <-ctx.Done():
			return fail(CodeRenewTimeout)
		}
		candidate := config.InspectCert(work, s)
		if newCertificate(candidate, old, s) {
			crt, err := os.ReadFile(candidate.CertPath)
			key, e := os.ReadFile(candidate.KeyPath)
			if err == nil && e == nil {
				return crt, key, ""
			}
			return fail(CodeRenewApply)
		}
		if ended {
			// Only normalized error codes may leave this function.
			msg := output.String()
			switch code := config.ClassifyCertFailure(msg, s.CertMode); code {
			case CodeCertPort80Busy, CodeCertPort80Unreachable, CodeCertRateLimited, CodeCertCFTokenBad:
				return fail(code)
			case CodeCertDNSMismatch:
				return fail(CodeRenewDNS)
			}
			if strings.Contains(strings.ToLower(msg), "timeout") || time.Since(start) >= 54*time.Second {
				return fail(CodeRenewTimeout)
			}
			if s.CertMode == config.CertModeDNS {
				return fail(CodeRenewDNS)
			}
			return fail(CodeRenewError)
		}
	}
}
