package config

import (
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRealityLifecycle(t *testing.T) {
	p := NewPaths(t.TempDir())
	s := Settings{Domain: "gateway.example.org", CertMode: CertModeManual, ListenAddr: "127.0.0.1"}
	st := State{Settings: s}
	input := AddInboundInput{Kind: string(ProtoReality), Port: "443", SNI: "target.example.com"}
	n, err := BuildInbound(input, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(n.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()) != n.PublicKey || len(n.ShortID) != 16 || n.ClientFingerprint != "chrome" || !UUIDRe.MatchString(n.UUID) {
		t.Fatal("bad identity")
	}
	st.Inbounds = []Inbound{n}
	st.Live = CloneInbounds(st.Inbounds)
	edited, err := UpdateInbound(AddInboundInput{Name: "Renamed"}, st, 0, nil)
	if err != nil || edited.PrivateKey != n.PrivateKey || edited.ShortID != n.ShortID || edited.UUID != n.UUID || edited.SNI != n.SNI {
		t.Fatal("edit changed credentials", err)
	}
	reset := RotateInboundCredentials(n)
	if reset.UUID == n.UUID || reset.PrivateKey == n.PrivateKey || reset.PublicKey == n.PublicKey || reset.ShortID == n.ShortID {
		t.Fatal("incomplete rotation")
	}
	server, err := CompileServerConfig(p, s, st.Live)
	if err != nil || !strings.Contains(string(server), n.PrivateKey) || strings.Contains(string(server), "certificate_path") {
		t.Fatal("server", err)
	}
	sub, err := CompileClientSingboxConfig(s, st.Live)
	if err != nil {
		t.Fatal(err)
	}
	clash, err := CompileClientClashConfig(s, st.Live)
	if err != nil {
		t.Fatal(err)
	}
	link := BuildShareURI(n, s)
	exits, err := ParseExits(link)
	if err != nil || len(exits) != 1 || exits[0].UUID != n.UUID {
		t.Fatal("share link", err)
	}
	for _, doc := range []string{string(sub), string(clash), link} {
		if strings.Contains(doc, n.PrivateKey) {
			t.Fatal("leaked key")
		}
		for _, v := range []string{n.SNI, n.PublicKey, n.ShortID, n.UUID, visionFlow} {
			if !strings.Contains(doc, v) {
				t.Fatal("missing public parameter")
			}
		}
	}
	b, err := ExportBackup(st, nil)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := DecodeBackup(b)
	if err != nil || backup.Managed.Nodes[0].RealityTarget != n.SNI {
		t.Fatal("backup target", err)
	}
	if core := os.Getenv("SINGGATE_TEST_CORE"); core != "" {
		client, _ := json.Marshal(map[string]any{"outbounds": BuildClientOutbounds(n, s)})
		for file, data := range map[string][]byte{"server.json": server, "client.json": client} {
			f := filepath.Join(t.TempDir(), file)
			if err := os.WriteFile(f, data, 0600); err != nil {
				t.Fatal(err)
			}
			if output, err := exec.Command(core, "check", "-c", f).CombinedOutput(); err != nil {
				t.Fatalf("%s: %s", file, output)
			}
		}
	}
}

func TestRealityPortAndTarget(t *testing.T) {
	in := AddInboundInput{Kind: string(ProtoReality), Port: "443"}
	for _, mode := range []CertMode{CertModeIP, CertModePort, CertModeDNS, CertModeManual, CertModeCFOrigin} {
		st := State{Settings: Settings{CertMode: mode}}
		_, err := BuildInbound(in, st, nil)
		if (err != nil) != (mode == CertModeIP || mode == CertModePort) {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if _, err := BuildInbound(in, st, func(int, []string) bool { return false }); err == nil {
			t.Fatal("occupied port accepted")
		}
	}
	for _, target := range []string{"*.example.com", "127.0.0.1", "https://example.org", "gateway.example.org"} {
		in.SNI = target
		if _, err := BuildInbound(in, State{Settings: Settings{CertMode: CertModeDNS, Domain: "gateway.example.org"}}, nil); err == nil {
			t.Fatal("bad target accepted")
		}
	}
}

func TestRealityDefaultTarget(t *testing.T) {
	for _, local := range realityTargets {
		st := State{Settings: Settings{CertMode: CertModeDNS, Domain: local}}
		input := AddInboundInput{Kind: string(ProtoReality), Port: "443", SNI: "  "}
		n, err := BuildInbound(input, st, nil)
		if err != nil || n.SNI == local || !slices.Contains(realityTargets, n.SNI) {
			t.Fatalf("local %q: target %q, error %v", local, n.SNI, err)
		}
		st.Inbounds = []Inbound{n}
		edited, err := UpdateInbound(AddInboundInput{Name: "Renamed"}, st, 0, nil)
		if err != nil || edited.SNI != n.SNI {
			t.Fatalf("edit changed target %q to %q: %v", n.SNI, edited.SNI, err)
		}
	}
}
