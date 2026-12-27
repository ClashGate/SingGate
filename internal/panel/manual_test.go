package panel

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

func manualFixture(t *testing.T, name string, validFor time.Duration) ([]byte, []byte) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(4), DNSNames: []string{name}, NotBefore: time.Now().Add(-2 * time.Hour), NotAfter: time.Now().Add(validFor)}
	der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: key})
}

func TestManualChoices(t *testing.T) {
	ctx := context.Background()
	pair := &config.ManualPair{Leaf: &x509.Certificate{DNSNames: []string{"*.example.com"}}}
	c, err := pair.Choices(ctx, "", "")
	if err != nil || c.Host != "" || len(c.Wildcards) != 1 || pair.Covers("example.com") || pair.Covers("*.example.com") {
		t.Fatal(c, err)
	}
	c, err = pair.Choices(ctx, "vpn.example.com", "")
	if err != nil || c.Host != "vpn.example.com" {
		t.Fatal(c, err)
	}
	pair.Leaf.DNSNames = nil
	pair.Leaf.IPAddresses = []net.IP{net.ParseIP("192.0.2.5")}
	if _, err = pair.Choices(ctx, "", "192.0.2.4"); err == nil {
		t.Fatal("accepted unrelated IP")
	}
	c, err = pair.Choices(ctx, "", "192.0.2.5")
	if err != nil || c.Host != "192.0.2.5" {
		t.Fatal(c, err)
	}
	crt, key := manualFixture(t, "vpn.example.com", -time.Hour)
	if _, err = config.ParseManual(crt, key); err == nil || err.Error() != "manual_validity" {
		t.Fatal(err)
	}
}

func TestManualSourceLifecycle(t *testing.T) {
	srv, p, pw, token := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)
	dir := t.TempDir()
	src := config.ManualSource{Cert: filepath.Join(dir, "server.pem"), Key: filepath.Join(dir, "server.key")}
	put := func(path string, data []byte) {
		t.Helper()
		if e := os.WriteFile(path, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	crt, key := manualFixture(t, "vpn.example.com", 24*time.Hour)
	next, nextKey := manualFixture(t, "vpn.example.com", 72*time.Hour)
	put(src.Cert, crt)
	put(src.Key, key)
	post := func(body any) map[string]any {
		_, res := postJSON(t, srv, cookie, csrf, "/api/cert/manual", body)
		raw, _ := json.Marshal(res)
		if bytes.Contains(raw, []byte("PRIVATE KEY")) {
			t.Fatal("private key in reply")
		}
		return res
	}
	body := map[string]any{"source": src}
	preview := post(body)
	if preview["ok"] != true || preview["choices"].(map[string]any)["host"] != "vpn.example.com" {
		t.Fatal(preview)
	}
	body["fingerprint"] = preview["fingerprint"]
	body["domain"] = "vpn.example.com"
	put(src.Cert, next)
	put(src.Key, nextKey)
	if post(body)["code"] != CodeManualChanged {
		t.Fatal("stale preview accepted")
	}
	put(src.Cert, crt)
	put(src.Key, key)
	apply := func(body map[string]any) {
		t.Helper()
		if res := post(body); res["running"] != true {
			t.Fatal(res)
		}
		for i := 0; i < 200 && srv.isCertTaskRunning(); i++ {
			time.Sleep(10 * time.Millisecond)
		}
		if srv.isCertTaskRunning() || !srv.certTask.ok {
			t.Fatal(srv.certTask.code)
		}
	}
	apply(body)
	st, _ := config.LoadState(p)
	if st.Settings.ManualSource != src || st.Settings.CertMode != config.CertModeManual {
		t.Fatal("source not saved")
	}
	check := func(want []byte, code string) {
		t.Helper()
		if srv.checkCertificate() != 6*time.Hour {
			t.Fatal("unexpected check interval")
		}
		b, _ := os.ReadFile(p.ManualCertPath())
		if !bytes.Equal(b, want) {
			t.Fatal("wrong active certificate")
		}
		f := config.LoadCertFailure(p)
		if code == "" && f != nil || code != "" && (f == nil || f.Code != code) {
			t.Fatal("unexpected failure", f)
		}
	}
	original := srv.ops.ReloadCore
	srv.ops.ReloadCore = func(config.Paths, []int) (string, error) { t.Fatal("unexpected reload"); return "", nil }
	check(crt, "")
	put(src.Cert, next)
	check(crt, CodeManualPair)
	bad, badKey := manualFixture(t, "unrelated.example.net", 48*time.Hour)
	put(src.Cert, bad)
	put(src.Key, badKey)
	check(crt, CodeManualTarget)
	put(src.Cert, next)
	put(src.Key, nextKey)
	srv.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("rejected") }
	check(crt, CodeRenewApply)
	srv.ops.ReloadCore = original
	check(next, "")
	if fi, err := os.Stat(src.Key); err != nil || fi.Mode().Perm() != 0600 {
		t.Fatal("source permissions modified")
	}
	upload := map[string]any{"chain": string(bad), "key": string(badKey)}
	preview = post(upload)
	if preview["choices"].(map[string]any)["host"] != "unrelated.example.net" {
		t.Fatal(preview)
	}
	upload["fingerprint"] = preview["fingerprint"]
	upload["domain"] = "unrelated.example.net"
	apply(upload)
	st, _ = config.LoadState(p)
	auth, _ := config.LoadPanelAuth(p)
	if st.Settings.ManualSource.External() || st.Settings.Domain != "unrelated.example.net" || st.Live[0].Password != "initial-password-1" || auth.SubToken != token {
		t.Fatal("upload did not preserve state")
	}
	check(bad, "")
}
