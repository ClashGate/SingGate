package config

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTrafficTrackerSingBoxMetadataType(t *testing.T) {
	var call atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" || r.Header.Get("Authorization") != "Bearer test-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch call.Add(1) {
		case 1:
			// Exact sing-box Clash API format: metadata.type = "<inboundType>/<inboundTag>"
			_, _ = w.Write([]byte(`{
				"uploadTotal": 1000,
				"downloadTotal": 5000,
				"connections": [
					{"id": "c1", "upload": 400, "download": 2000, "metadata": {"type": "anytls/AnyTLS"}},
					{"id": "c2", "upload": 600, "download": 3000, "metadata": {"type": "shadowsocks/ShadowTLS-ss-in"}}
				]
			}`))
		case 2:
			// Incremental update on same connections
			_, _ = w.Write([]byte(`{
				"uploadTotal": 1500,
				"downloadTotal": 7500,
				"connections": [
					{"id": "c1", "upload": 900, "download": 4500, "metadata": {"type": "anytls/AnyTLS"}},
					{"id": "c2", "upload": 600, "download": 3000, "metadata": {"type": "shadowsocks/ShadowTLS-ss-in"}}
				]
			}`))
		default:
			// Core restarted: totals reset to lower values, new connection on Hysteria2
			_, _ = w.Write([]byte(`{
				"uploadTotal": 200,
				"downloadTotal": 800,
				"connections": [
					{"id": "c3", "upload": 200, "download": 800, "metadata": {"type": "hysteria2/Hysteria2"}}
				]
			}`))
		}
	}))
	defer srv.Close()

	var port int
	if idx := strings.LastIndex(srv.URL, ":"); idx > 0 {
		for _, ch := range srv.URL[idx+1:] {
			port = port*10 + int(ch-'0')
		}
	}

	p := NewPaths(t.TempDir())
	tracker := NewTrafficTracker(p)
	settings := Settings{ClashAPIPort: port, ClashAPISecret: "test-secret"}

	// First poll with save interval 10s saves immediately because lastSaved is zero
	st1 := tracker.PollWithSaveInterval(settings, 10*time.Second)
	if st1.ByNode["AnyTLS"].Up != 400 || st1.ByNode["AnyTLS"].Down != 2000 {
		t.Fatalf("poll 1 AnyTLS mismatch: %+v", st1.ByNode["AnyTLS"])
	}
	if st1.ByNode["ShadowTLS-ss-in"].Up != 600 || st1.ByNode["ShadowTLS-ss-in"].Down != 3000 {
		t.Fatalf("poll 1 ShadowTLS-ss-in mismatch: %+v", st1.ByNode["ShadowTLS-ss-in"])
	}
	if _, err := os.Stat(p.TrafficJSON); err != nil {
		t.Fatalf("expected traffic.json written on initial poll: %v", err)
	}

	// Second poll within 10s updates in-memory totals cleanly
	st2 := tracker.PollWithSaveInterval(settings, 10*time.Second)
	if st2.TotalUp != 1500 || st2.TotalDown != 7500 {
		t.Fatalf("poll 2 totals mismatch: up=%d down=%d", st2.TotalUp, st2.TotalDown)
	}
	if st2.ByNode["AnyTLS"].Up != 900 || st2.ByNode["AnyTLS"].Down != 4500 {
		t.Fatalf("poll 2 AnyTLS mismatch: %+v", st2.ByNode["AnyTLS"])
	}

	// Third poll (direct Poll flushes immediately) after core counter reset
	st3 := tracker.Poll(settings)
	if st3.TotalUp != 1700 || st3.TotalDown != 8300 {
		t.Fatalf("poll 3 reset totals mismatch: up=%d down=%d", st3.TotalUp, st3.TotalDown)
	}
	if st3.ByNode["AnyTLS"].Up != 900 || st3.ByNode["Hysteria2"].Down != 800 {
		t.Fatalf("poll 3 per-node mismatch: %+v", st3.ByNode)
	}

	// Reload from disk verifies persistence
	persisted := LoadTraffic(p)
	if persisted.ByNode["AnyTLS"].Down != 4500 || persisted.ByNode["Hysteria2"].Up != 200 {
		t.Fatalf("persisted traffic mismatch: %+v", persisted.ByNode)
	}
	_ = fmt.Sprint(persisted)
}
