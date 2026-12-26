package panel

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestInventoryCacheRoundTrip(t *testing.T) {
	p := config.NewPaths(t.TempDir())
	s := Server{paths: p}
	peers := []peerRecord{
		{Origin: "https://a.example.org:8443", NodeName: "Alpha", Product: "singgate"},
		{Origin: "https://b.example.org:8443", NodeName: "Beta", Product: "clashgate"},
	}
	if got := s.loadInventoryCache(peers); got != nil {
		t.Fatalf("expected nil cache when missing, got %+v", got)
	}
	nodes := []nodeSummary{{Name: "n1", Protocol: config.ProtoAnyTLS, Status: "listening", ClashCompatible: true}}
	s.saveInventoryCache([]memberView{
		{Origin: peers[0].Origin, NodeName: "OldAlpha", Status: "online", Inventory: "ok", Nodes: &nodes},
	})
	got := s.loadInventoryCache(peers)
	if len(got) != 1 || got[0].NodeName != "Alpha" || got[0].Nodes == nil || len(*got[0].Nodes) != 1 {
		t.Fatalf("unexpected loaded cache: %+v", got)
	}
	s.upsertInventoryCache(memberView{Origin: peers[1].Origin, NodeName: "Beta", Status: "online", Inventory: "ok"})
	if got := s.loadInventoryCache(peers); len(got) != 2 {
		t.Fatalf("expected 2 cached members after upsert, got %d", len(got))
	}
	s.pruneInventoryCache(map[string]bool{peers[1].Origin: true})
	if got := s.loadInventoryCache(peers); len(got) != 1 || got[0].Origin != peers[1].Origin {
		t.Fatalf("expected only Beta after prune, got %+v", got)
	}
}

func TestMasqueStateAndEndpointBuilder(t *testing.T) {
	p := config.NewPaths(t.TempDir())
	s := Server{paths: p}
	if st := s.loadMasqueState(); st.Status != "idle" || st.Name != MasqueDefaultName {
		t.Fatalf("expected default idle state, got %+v", st)
	}
	if err := s.saveMasqueState(MasqueState{Status: "pending", Name: MasqueDefaultName, Updated: time.Now().Add(-5 * time.Minute).Unix()}); err != nil {
		t.Fatal(err)
	}
	if st := s.loadMasqueState(); st.Status != "idle" {
		t.Fatalf("expected stale pending state to reset to idle, got %+v", st)
	}

	edgeKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	edgeDER, err := x509.MarshalPKIXPublicKey(&edgeKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := edgePublicKeyPinB64(base64.StdEncoding.EncodeToString(edgeDER))
	if err != nil || pin == "" {
		t.Fatalf("edgePublicKeyPinB64 failed: %v", err)
	}
	_, certPEM, keyPEM, err := generateMasqueClientIdentity()
	if err != nil {
		t.Fatal(err)
	}
	ep, rawJSON, err := buildMasqueClientEndpoint("162.159.198.1", 443, []string{"172.16.0.2/32"}, pin, certPEM, keyPEM)
	if err != nil {
		t.Fatalf("buildMasqueClientEndpoint failed: %v", err)
	}
	if ep["type"] != "masque-client" || !strings.Contains(rawJSON, `"disable_capsule_context_id":true`) {
		t.Fatalf("unexpected masque endpoint json: %s", rawJSON)
	}

	srv := NewServer(p, nil, false, &CoreOps{
		QueryCoreStatus: func(config.Paths) config.CoreRuntimeStatus { return config.CoreRuntimeStatus{Active: "inactive"} },
		GetHostInfo:     func(config.Settings) config.HostInfo { return config.HostInfo{} },
	})
	req := httptest.NewRequest(http.MethodPost, "/api/masque/register", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	srv.masqueRunning = true
	srv.handleMasqueRegister(rec, req, "tok", config.Session{CSRF: "csrf"})
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp["ok"] != true {
		t.Fatalf("expected ok response when already running, got %s", rec.Body.String())
	}
}

func TestInventoryIsolation(t *testing.T) {
	var s Server
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	finish, err := s.beginInventory(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.beginInventory(ctx, "b")
	if err != nil {
		t.Fatal("independent peer blocked", err)
	}
	other()
	wait, stop := context.WithTimeout(ctx, 20*time.Millisecond)
	defer stop()
	if _, err := s.beginInventory(wait, "a"); err != context.DeadlineExceeded {
		t.Fatalf("expected same-peer wait timeout, got %v", err)
	}
	finish()
	next, err := s.beginInventory(ctx, "a")
	if err != nil {
		t.Fatal("peer not released", err)
	}
	next()
}

func TestBackupWarningsAndRecovery(t *testing.T) {
	s, paths, _, _ := setupTestServer(t)
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	// Block both destinations even when the test runs as root.
	for _, name := range []string{"singbox.json", "clash.yaml"} {
		if err := os.MkdirAll(filepath.Join(paths.ClientDir, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	s.refreshClientCopies(st)
	state := s.buildClientState("test")
	if strings.Join(state.BackupFailures, ",") != "singbox.json,clash.yaml" {
		t.Fatalf("missing warnings: %v", state.BackupFailures)
	}
	raw, err := json.Marshal(state)
	if err != nil || strings.Contains(string(raw), "all_outbounds_json") || !strings.Contains(string(raw), "all_nodes") {
		t.Fatal("unexpected state export")
	}
	for i, name := range []string{"singbox.json", "clash.yaml"} {
		path := filepath.Join(paths.ClientDir, name)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		s.refreshClientCopies(st)
		if got := s.failedClientCopies(); len(got) != 1-i || (i == 0 && got[0] != "clash.yaml") {
			t.Fatalf("incorrect warning after recovering %s: %v", name, got)
		}
		if data, err := os.ReadFile(path); err != nil || len(data) == 0 {
			t.Fatalf("missing recovered %s: %v", name, err)
		}
	}
}

func TestInventoryFailureCounts(t *testing.T) {
	var v clusterView
	for _, status := range []string{"ok", "denied", "unreachable", "incompatible"} {
		v.Members = append(v.Members, memberView{Inventory: status})
	}
	if p := v.inventoryFailures(); p["failed"] != 3 || p["total"] != 4 {
		t.Fatalf("unexpected counts: %v", p)
	}
	v.Members = v.Members[:1]
	if v.inventoryFailures() != nil {
		t.Fatal("healthy inventory reported as partial")
	}
}
