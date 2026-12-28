package panel

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestImportSameHostDifferentPorts(t *testing.T) {
	testImportOrigins(t, "https://edge.example.org:8443", "https://edge.example.org:9443")
}

func TestImportTruncatedHostPrefixes(t *testing.T) {
	testImportOrigins(t, "https://this-is-a-long-peer-host-a.example.org", "https://this-is-a-long-peer-host-b.example.org")
}

func testImportOrigins(t *testing.T, first, second string) {
	t.Helper()
	s, p, _, token := setupTestServer(t)
	peers := []peerRecord{{Origin: first}, {Origin: second}}
	for i := range peers {
		peers[i].IncomingHash = digestKey(peers[i].Origin)
		peers[i].Outgoing = digestKey("out" + peers[i].Origin)
	}
	if err := s.savePeersLocked(peers); err != nil {
		t.Fatal(err)
	}
	node := nodeSummary{Name: "Tokyo", Protocol: config.ProtoHysteria2, Status: "listening", Outbounds: []map[string]any{{"type": "hysteria2", "tag": "Tokyo", "server": "edge.example.org", "server_port": float64(24443)}}}
	for i, peer := range peers {
		node.Outbounds[0]["server_port"] = float64(24443 + i)
		if err := s.reconcileImportedNodes(peer, []nodeSummary{node}, node.Name); err != nil {
			t.Fatalf("import %s: %v", peer.Origin, err)
		}
	}
	st, err := config.LoadState(p)
	if err != nil || len(st.ImportedNodes) != 2 {
		t.Fatalf("imports = %d, err = %v", len(st.ImportedNodes), err)
	}
	a, b := st.ImportedNodes[0], st.ImportedNodes[1]
	if a.Tag != makeImportedTag(peers[0].Origin, node.Name) || b.Tag == a.Tag || a.NodeName != node.Name || b.NodeName != node.Name {
		t.Fatalf("unexpected names %q %q", a.Tag, b.Tag)
	}
	if want := a.Tag + "-" + digestKey(second + "\n" + node.Name)[:10]; b.Tag != want {
		t.Errorf("second tag = %q, want %q", b.Tag, want)
	}
	raw, err := os.ReadFile(p.ConfigJSON)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/sub/"+token+"/singbox.json", nil))
	for kind, data := range map[string][]byte{"server": raw, "client": w.Body.Bytes()} {
		var doc struct {
			Outbounds []struct {
				Tag  string
				Port int `json:"server_port"`
			}
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		ports := map[string]int{}
		for _, o := range doc.Outbounds {
			ports[o.Tag] = o.Port
		}
		if ports[a.Tag] != 24443 || ports[b.Tag] != 24444 {
			t.Fatalf("%s lost an import", kind)
		}
	}
	if err := s.unimportMemberNode(peers[0].Origin, node.Name); err != nil {
		t.Fatal(err)
	}
	if err := s.reconcileImportedNodes(peers[1], []nodeSummary{node}, node.Name); err != nil {
		t.Fatal(err)
	}
	st, err = config.LoadState(p)
	if err != nil || len(st.ImportedNodes) != 1 || st.ImportedNodes[0].Tag != b.Tag {
		t.Fatalf("surviving subscription tag changed: %v", err)
	}
}

func TestImportTagConflictsInBothDirections(t *testing.T) {
	peer := peerRecord{Origin: "https://edge.example.org", Outgoing: digestKey("out"), IncomingHash: digestKey("in")}
	node := nodeSummary{Name: "Tokyo", Protocol: config.ProtoAnyTLS, Status: "listening", Outbounds: []map[string]any{{"type": "anytls", "tag": "Tokyo"}}}
	tag := makeImportedTag(peer.Origin, node.Name)
	for _, first := range []string{"outbound", "routing", "cluster"} {
		t.Run(first, func(t *testing.T) {
			s, p, pw, _ := setupTestServer(t)
			if err := s.savePeersLocked([]peerRecord{peer}); err != nil {
				t.Fatal(err)
			}
			c, csrf := loginTestUser(t, s, pw)
			outbound := map[string]string{"raw": `{"type":"http","tag":"` + tag + `","server":"proxy.example.org","server_port":8888}`}
			if first == "outbound" {
				if status, res := postJSON(t, s, c, csrf, "/api/outbounds", outbound); status != 200 {
					t.Fatal(res["code"])
				}
			}
			if first == "routing" {
				rule := config.RouteGroup{Name: tag, Members: []string{"direct"}, Matches: []string{"example.org"}}
				if status, res := postJSON(t, s, c, csrf, "/api/routing", config.Routing{Groups: []config.RouteGroup{rule}}); status != 200 {
					t.Fatal(res["code"])
				}
			}
			err := s.reconcileImportedNodes(peer, []nodeSummary{node}, node.Name)
			if first != "cluster" {
				ve, ok := err.(*config.ValidationError)
				if !ok || ve.Code != CodeDuplicateNodeName || ve.Params["name"] != node.Name {
					t.Fatalf("draft conflict: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for path, body := range map[string]any{"/api/outbounds": outbound, "/api/inbounds": map[string]string{"kind": "anytls", "name": tag, "port": "25777"}} {
				status, res := postJSON(t, s, c, csrf, path, body)
				params, _ := res["params"].(map[string]any)
				if status != 400 || res["code"] != CodeDuplicateNodeName || params["name"] != tag {
					t.Errorf("%s shadowed an existing import: %v", path, res["code"])
				}
			}
			st, err := config.LoadState(p)
			if err != nil || len(config.ComputePending(st)) != 0 {
				t.Fatal("failed import changed draft")
			}
		})
	}
}

func TestInventoryPortlessStatus(t *testing.T) {
	s, p, _, _ := setupTestServer(t)
	peer := peerRecord{Origin: "https://edge.example.org", Outgoing: digestKey("out"), IncomingHash: digestKey("in"), ShareInventory: true}
	if err := s.savePeersLocked([]peerRecord{peer}); err != nil {
		t.Fatal(err)
	}
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.Tailscale.Enabled = true
	st.Live = []config.Inbound{{Name: "TS", Kind: config.ProtoTailscale}, {Name: "CF", Kind: config.ProtoCloudflared}}
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	inv, err := s.localInventory(inventoryToken(peer.IncomingHash, digestKey(peer.Outgoing)))
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range *inv.Nodes {
		if node.Status != "listening" {
			t.Errorf("%s on active core: %s", node.Name, node.Status)
		}
	}
}

func TestImportDetourCollisionAcrossPeers(t *testing.T) {
	s, p, _, _ := setupTestServer(t)
	a := peerRecord{Origin: "https://edge.example.org:8443", IncomingHash: digestKey("a"), Outgoing: digestKey("out-a")}
	b := peerRecord{Origin: "https://edge.example.org:9443", IncomingHash: digestKey("b"), Outgoing: digestKey("out-b")}
	if err := s.savePeersLocked([]peerRecord{a, b}); err != nil {
		t.Fatal(err)
	}
	primary := nodeSummary{Name: "edge", Protocol: config.ProtoShadowTLS, Status: "listening", Outbounds: []map[string]any{{"type": "shadowsocks"}, {"type": "shadowtls"}}}
	detour := nodeSummary{Name: "edge-1", Protocol: config.ProtoAnyTLS, Status: "listening", Outbounds: []map[string]any{{"type": "anytls"}}}
	if err := s.reconcileImportedNodes(a, []nodeSummary{primary}, primary.Name); err != nil {
		t.Fatal(err)
	}
	if err := s.reconcileImportedNodes(b, []nodeSummary{detour}, detour.Name); err != nil {
		t.Fatal(err)
	}
	st, err := config.LoadState(p)
	if err != nil || len(st.ImportedNodes) != 2 || st.ImportedNodes[1].Tag != makeImportedTag(b.Origin, detour.Name)+"-"+digestKey(b.Origin + "\n" + detour.Name)[:10] {
		t.Fatalf("detour collision: %v", err)
	}
}
