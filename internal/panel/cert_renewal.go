package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

type renewalFailure struct {
	At       int64  `json:"at"`
	Code     string `json:"code"`
	Attempts int    `json:"attempts"`
	Manual   bool   `json:"manual"`
}
type renewalRecord struct {
	Started  int64
	Identity string
	Expiry   int64
	Attempts int
	Next     int64
	Failure  *renewalFailure
}

func recordFile(p config.Paths) string { return filepath.Join(p.Root, "cert-renewal.json") }
func loadRecord(p config.Paths, s config.Settings, c config.CertInfo) (renewalRecord, error) {
	fresh := renewalRecord{Identity: config.RenewedDir(p, s), Expiry: c.NotAfter}
	raw, err := os.ReadFile(recordFile(p))
	if errors.Is(err, os.ErrNotExist) {
		return fresh, nil
	}
	if err != nil {
		return fresh, err
	}
	var r renewalRecord
	if err = json.Unmarshal(raw, &r); err != nil {
		return fresh, err
	}
	if r.Identity != fresh.Identity || r.Expiry != fresh.Expiry {
		return fresh, nil
	}
	return r, nil
}
func (r renewalRecord) save(p config.Paths) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return config.AtomicWrite(recordFile(p), raw, 0600)
}
func (r renewalRecord) eligible(now time.Time) bool { return r.Attempts < 3 && now.Unix() >= r.Next }
func (r *renewalRecord) reserve(c config.CertInfo, now time.Time) {
	r.Attempts++
	spacing := min(12*time.Hour, time.Duration(c.NotAfter-c.RenewAt)*time.Second/4)
	r.Next = now.Add(max(time.Hour, spacing)).Unix()
}
func lastRenewalFailure(p config.Paths, s config.Settings, c config.CertInfo) *renewalFailure {
	if !c.RenewalDue {
		return nil
	}
	r, err := loadRecord(p, s, c)
	if err != nil {
		return &renewalFailure{At: time.Now().Unix(), Code: CodeRenewApply}
	}
	if r.Started > 0 && time.Since(time.Unix(r.Started, 0)) > 3*time.Minute {
		return &renewalFailure{At: r.Started, Attempts: r.Attempts, Code: CodeRenewApply}
	}
	return r.Failure
}

func (s *Server) watchCertificate(ctx context.Context) {
	for {
		delay := s.checkCertificate()
		select {
		case <-ctx.Done():
			return
		case <-s.certWake:
		case <-time.After(delay):
		}
	}
}

func (s *Server) checkCertificate() time.Duration {
	st, err := config.LoadState(s.paths)
	if err != nil || s.isCertTaskRunning() {
		return time.Minute
	}
	if !st.CustomActive() && st.Settings.CertMode == config.CertModeManual && st.Settings.ManualSource.External() {
		s.syncExternal(st.Settings)
		return 6 * time.Hour
	}
	if st.CustomActive() || !config.ManagedACME(st.Settings) {
		return 6 * time.Hour
	}
	c := config.InspectCert(s.paths, st.Settings)
	if c.RenewAt == 0 {
		return time.Hour
	}
	// Migrate previously issued managed configurations once after upgrade.
	if hasProvider(s.paths) {
		if err := s.pinManagedCertificate(); err != nil {
			log.Printf("certificate activation: %v", err)
		}
	}
	if !c.RenewalDue {
		return min(6*time.Hour, max(time.Minute, time.Until(time.Unix(c.RenewAt, 0))))
	}
	r, err := loadRecord(s.paths, st.Settings, c)
	if err != nil || r.Attempts >= 3 {
		return 6 * time.Hour
	}
	if !r.eligible(time.Now()) {
		return min(6*time.Hour, time.Until(time.Unix(r.Next, 0))+time.Second)
	}
	if s.beginCertTask("auto-renew") {
		s.runRenew(true)
	}
	return time.Minute
}
func hasProvider(p config.Paths) bool {
	raw, err := os.ReadFile(p.ConfigJSON)
	var v struct {
		Providers []struct{ Type string } `json:"certificate_providers"`
	}
	if err != nil || json.Unmarshal(raw, &v) != nil {
		return false
	}
	for _, a := range v.Providers {
		if a.Type == "acme" {
			return true
		}
	}
	return false
}
func (s *Server) pinManagedCertificate() error {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		return err
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.isCertTaskRunning() {
		return nil
	}
	st, err := config.LoadState(s.paths)
	if err != nil || st.CustomActive() || !config.ManagedACME(st.Settings) || !hasProvider(s.paths) {
		return err
	}
	return activateCertificate(s.paths, s.ops, st)
}

func (s *Server) handleRenew(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	if !s.beginCertTask("renew") {
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}
	go s.runRenew(false)
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "running": true, "code": CodeCertTaskStarted})
}
func (s *Server) runRenew(auto bool) {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		s.finishCertTask(false, CodeRenewApply, nil, "")
		return
	}
	defer unlock()
	code := renewCertificate(s.paths, s.ops, auto, &s.stateMu)
	s.certReload.Invalidate()
	s.finishCertTask(code == CodeRenewed, code, nil, "")
}

func renewCertificate(p config.Paths, ops CoreOps, auto bool, mu sync.Locker) string {
	st, err := config.LoadState(p)
	if err != nil || st.CustomActive() {
		return CodeRenewNotDue
	}
	settings := st.Settings
	c := config.InspectCert(p, settings)
	if !c.RenewalDue {
		return CodeRenewNotDue
	}
	r, err := loadRecord(p, settings, c)
	if err != nil {
		return CodeRenewApply
	}
	now := time.Now()
	if auto {
		if !r.eligible(now) {
			return CodeRenewNotDue
		}
		r.reserve(c, now)
		// Persist before contacting the issuer, even if the service is interrupted.
		r.Started = now.Unix()
		if r.save(p) != nil {
			return CodeRenewApply
		}
	}
	fail := func(code string) string {
		r.Started = 0
		r.Failure = &renewalFailure{At: time.Now().Unix(), Code: code, Attempts: r.Attempts, Manual: !auto}
		if err := r.save(p); err != nil {
			return CodeRenewApply
		}
		return code
	}
	if hasProvider(p) {
		mu.Lock()
		cur, e := config.LoadState(p)
		if e == nil && !cur.CustomActive() {
			e = activateCertificateWith(p, ops, cur, true)
		}
		mu.Unlock()
		if e != nil || hasProvider(p) {
			return fail(CodeRenewApply)
		}
	}
	if port := settings.ValidationPort(); port != 0 {
		if !ops.PortIsAvailable(port, []string{"tcp"}) {
			if port == 80 {
				port = 443
			} else {
				port = 80
			}
			if !ops.PortIsAvailable(port, []string{"tcp"}) {
				return fail(CodeRenewBusy)
			}
			settings.ACMETLSALPN = port == 443
		}
		ops.OpenFirewall([]string{fmt.Sprintf("%d/tcp", port)})
	}
	if ops.IssueRenewal == nil {
		return fail(CodeRenewApply)
	}
	crt, key, code := ops.IssueRenewal(p, settings, c)
	if code != "" {
		return fail(code)
	}
	mu.Lock()
	defer mu.Unlock()
	cur, err := config.LoadState(p)
	if err != nil || cur.CustomActive() || config.RenewedDir(p, cur.Settings) != r.Identity || config.InspectCert(p, cur.Settings).NotAfter != c.NotAfter {
		return fail(CodeRenewApply)
	}
	if err := config.EnsureCoreDir(filepath.Dir(r.Identity), 0o750); err != nil {
		return fail(CodeRenewApply)
	}
	if err := config.EnsureCoreDir(r.Identity, 0o750); err != nil {
		return fail(CodeRenewApply)
	}
	// Publish the certificate last so readers never discover a partial pair.
	base := filepath.Join(r.Identity, fmt.Sprint(time.Now().UnixNano()))
	if config.AtomicWrite(base+".key", key, 0640) != nil || config.AtomicWrite(base+".crt", crt, 0640) != nil || !newCertificate(config.InspectCert(p, settings), c, settings) || activateCertificate(p, ops, cur) != nil {
		os.Remove(base + ".crt")
		os.Remove(base + ".key")
		return fail(CodeRenewApply)
	}
	if cur.Settings.ACMETLSALPN != settings.ACMETLSALPN {
		cur.Settings.ACMETLSALPN = settings.ACMETLSALPN
		_ = config.SaveState(p, cur)
	}
	if filepath.Dir(c.CertPath) == r.Identity {
		os.Remove(c.CertPath)
		os.Remove(c.KeyPath)
	}
	os.Remove(recordFile(p))
	return CodeRenewed
}
func newCertificate(c, old config.CertInfo, s config.Settings) bool {
	if !c.Valid || c.NotAfter <= old.NotAfter || c.RenewalDue {
		return false
	}
	_, err := config.ValidateCertPair(c.CertPath, c.KeyPath, config.BaseDomain(s))
	return err == nil
}
func activateCertificate(p config.Paths, ops CoreOps, st config.State) error {
	return activateCertificateWith(p, ops, st, false)
}
func activateCertificateWith(p config.Paths, ops CoreOps, st config.State, pinAny bool) error {
	old, err := os.ReadFile(p.ConfigJSON)
	if err != nil {
		return err
	}
	raw, err := compileLiveServer(p, st, st.Settings, false, pinAny)
	if err != nil {
		return err
	}
	tmp := p.ConfigJSON + ".renew"
	defer os.Remove(tmp)
	if err = config.AtomicWrite(tmp, raw, 0640); err != nil {
		return err
	}
	if _, err = ops.ValidateConfig(p, tmp); err != nil {
		return err
	}
	if err = os.Rename(tmp, p.ConfigJSON); err != nil {
		return err
	}
	ports := config.ExpectedCorePorts(st, ClusterInboundPort(p))
	if _, err = ops.ReloadCore(p, ports); err != nil {
		if e := config.AtomicWrite(p.ConfigJSON, old, 0640); e != nil {
			return errors.Join(err, e)
		}
		_, e := ops.ReloadCore(p, ports)
		return errors.Join(err, e)
	}
	return nil
}
