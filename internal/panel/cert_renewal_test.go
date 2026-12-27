package panel

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"

	"github.com/ClashGate/SingGate/internal/config"
	"testing"
	"time"
)

func TestRenewalLimitAcrossRestarts(t *testing.T) {
	p := config.NewPaths(t.TempDir())
	s := config.Settings{CertMode: config.CertModeIP, Domain: "192.0.2.8"}
	now := time.Now()
	c := config.CertInfo{RenewalDue: true, RenewAt: now.Unix(), NotAfter: now.Add(52 * time.Hour).Unix(), Valid: true}
	for n := 1; n <= 3; n++ {
		r, err := loadRecord(p, s, c)
		if err != nil || !r.eligible(now) {
			t.Fatal(n, r, err)
		}
		r.reserve(c, now)
		r.Failure = &renewalFailure{Code: CodeRenewBusy, Attempts: r.Attempts}
		if r.save(p) != nil || r.eligible(now.Add(time.Hour)) {
			t.Fatal("rapid retry")
		}
		now = now.Add(12 * time.Hour)
	}
	r, err := loadRecord(p, s, c)
	if err != nil || r.eligible(now.Add(100*time.Hour)) || lastRenewalFailure(p, s, c).Attempts != 3 {
		t.Fatal(r, err)
	}
	if newCertificate(c, c, s) {
		t.Fatal("old valid certificate accepted")
	}
	c.NotAfter++
	if lastRenewalFailure(p, s, c) != nil {
		t.Fatal("stale error after replacement")
	}
}

func TestRenewalLifecycle(t *testing.T) {
	srv, p, _, _ := setupTestServer(t)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	s := st.Settings
	pair := func(days int) ([]byte, []byte) {
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		tpl := &x509.Certificate{SerialNumber: big.NewInt(int64(days)), DNSNames: []string{s.Domain}, NotBefore: time.Now().Add(-time.Duration(90-days) * 24 * time.Hour), NotAfter: time.Now().Add(time.Duration(days) * 24 * time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
		if err != nil {
			t.Fatal(err)
		}
		key, err := x509.MarshalECPrivateKey(priv)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: key})
	}
	raw, err := CompileLiveServer(p, st, s)
	if err != nil {
		t.Fatal(err)
	}
	if err = config.AtomicWrite(p.ConfigJSON, raw, 0640); err != nil {
		t.Fatal(err)
	}
	crt, key := pair(26)
	base := filepath.Join(p.ACMEDir, "certificates", "ca", s.Domain, s.Domain)
	if config.AtomicWrite(base+".crt", crt, 0640) != nil || config.AtomicWrite(base+".key", key, 0640) != nil {
		t.Fatal("fixture")
	}
	if !config.InspectCert(p, s).RenewalDue {
		t.Fatal("26 days remaining on 90-day certificate must be due")
	}
	ops := srv.ops
	ops.PortIsAvailable = func(int, []string) bool { return false }
	ops.OpenFirewall = func([]string) {}
	run := func(auto bool) string { return renewCertificate(p, ops, auto, &srv.stateMu) }
	if code := run(true); code != CodeRenewBusy || hasProvider(p) {
		t.Fatalf("conflict: %s", code)
	}
	if code := run(true); code != CodeRenewNotDue {
		t.Fatal(code)
	}
	ops.PortIsAvailable = func(port int, _ []string) bool { return port == 443 }
	ops.IssueRenewal = func(_ config.Paths, selected config.Settings, _ config.CertInfo) ([]byte, []byte, string) {
		if selected.ValidationPort() != 443 {
			t.Fatal("did not switch to 443")
		}
		return crt, key, ""
	}
	if code := run(false); code != CodeRenewApply {
		t.Fatal("old valid pair accepted", code)
	}
	if f := lastRenewalFailure(p, s, config.InspectCert(p, s)); f == nil || !f.Manual || f.Attempts != 1 {
		t.Fatalf("manual changed attempts %+v", f)
	}
	crt, key = pair(90)
	if code := run(false); code != CodeRenewed {
		t.Fatal(code)
	}
	c := config.InspectCert(p, s)
	raw, err = os.ReadFile(p.ConfigJSON)
	if err != nil || !bytes.Contains(raw, []byte(c.CertPath)) || hasProvider(p) || c.RenewalDue || !c.Valid || lastRenewalFailure(p, s, c) != nil {
		t.Fatalf("activation: %+v", c)
	}
	if code := run(false); code != CodeRenewNotDue {
		t.Fatal(code)
	}
}
