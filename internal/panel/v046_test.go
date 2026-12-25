package panel

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
