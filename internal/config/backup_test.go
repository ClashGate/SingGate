package config

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestBackupPortability(t *testing.T) {
	p := NewPaths(t.TempDir())
	secret := TokenHex(20)
	n := Inbound{Kind: ProtoMixed, Name: "office", Port: 30501, ID: secret, Password: secret, Username: secret}
	st := State{Settings: Settings{CFToken: secret, ClashAPISecret: secret, Domain: "private.example.org"}, Live: []Inbound{n}, Inbounds: []Inbound{n}}
	st.LiveSources = []Source{{Name: "local", URL: "https://example.org/" + secret, Nodes: []Exit{{Password: secret}}}}
	blob, e := ExportBackup(st, nil)
	if e != nil {
		t.Fatal(e)
	}
	z, _ := gzip.NewReader(bytes.NewReader(blob))
	raw, _ := io.ReadAll(z)
	z.Close()
	if bytes.Contains(raw, []byte(secret)) || bytes.Contains(raw, []byte("example.org")) {
		t.Fatal("private field exported")
	}
	b, e := DecodeBackup(blob)
	if e != nil {
		t.Fatal(e)
	}
	local := State{Settings: Settings{CertMode: CertModeManual, Domain: "destination.example.org"}}
	plan, e := b.Plan(p, local, nil)
	if e != nil || len(plan.Added) != 1 || plan.State.Live[0].Password == secret || plan.State.Live[0].Password == "" || !reflect.DeepEqual(plan.State.Settings, local.Settings) {
		t.Fatal("fresh credentials or local settings")
	}
	again, e := b.Plan(p, plan.State, nil)
	if e != nil || len(again.Added) != 0 || again.State.Live[0].Password != plan.State.Live[0].Password {
		t.Fatal("existing credential changed")
	}
	b.Managed.Nodes[0].Port++
	if _, e = b.Plan(p, plan.State, nil); e == nil {
		t.Fatal("conflicting listener accepted")
	}
	b.Managed.Nodes[0].Port = 80
	if _, e = b.Plan(p, local, nil); e == nil {
		t.Fatal("privileged listener accepted")
	}
}

func TestBackupBounds(t *testing.T) {
	valid, _ := ExportBackup(State{}, nil)
	b, e := DecodeBackup(valid)
	if e != nil {
		t.Fatal(e)
	}
	b.Version = "0.00"
	version, _ := json.Marshal(b)
	pack := func(s string) []byte {
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		z.Write([]byte(s))
		z.Close()
		return buf.Bytes()
	}
	for _, blob := range [][]byte{nil, valid[:len(valid)-1], append(bytes.Clone(valid), valid...), make([]byte, MaxArchive+1), pack(strings.Repeat(" ", maxPayload+1)), pack(string(version)), pack(`{"format":"x","format":"y"}`), pack(`{"file":"unexpected"}`)} {
		if _, err := DecodeBackup(blob); err == nil {
			t.Fatal("malformed archive accepted")
		}
	}
}

func TestFragmentBackupRestoreKeepsManagedConfig(t *testing.T) {
	p := NewPaths(t.TempDir())
	settings := Settings{CertMode: CertModeManual, LiveFragment: `{"log":{"level":"info"}}`, CustomServerEnabled: true}
	inb := Inbound{ID: "cf1", Kind: ProtoCloudflared, Name: "cf", TunnelToken: "tunnel-secret"}
	st := State{Settings: settings, Live: []Inbound{inb}, Inbounds: []Inbound{inb}}
	base, err := CompileRoutedServer(p, settings, st.Live, nil, Routing{Final: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	if err = AtomicWrite(p.ConfigJSON, base, 0o640); err != nil {
		t.Fatal(err)
	}
	blob, err := ExportBackup(st, base)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeBackup(blob)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := b.Plan(p, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.State.ManualConfig || !bytes.Contains(plan.Server, []byte(`"level": "info"`)) || plan.State.Settings.LiveFragment == "" {
		t.Fatal("missing managed fragment")
	}
}

func TestBackupIgnoresLegacyClientRouting(t *testing.T) {
	legacy := ClientRouting{
		Routing: Routing{
			Groups: []RouteGroup{{Name: "work", Members: []string{"direct"}, Matches: []string{"example.org"}}},
			Final:  "work",
		},
		DisableRegional: true,
	}
	st := State{ClientRouting: legacy, LiveClientRouting: legacy}
	blob, err := ExportBackup(st, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeBackup(blob)
	if err != nil {
		t.Fatal(err)
	}
	if b.Managed == nil || b.Managed.Client.DisableRegional || len(b.Managed.Client.Groups) != 0 || b.Managed.Client.Final != "" {
		t.Fatal("export retained legacy client routing")
	}
	b.Managed.Server = Routing{Final: "direct"}
	b.Managed.Client = ClientRouting{Routing: Routing{Final: "missing"}, DisableRegional: true}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var archived bytes.Buffer
	z := gzip.NewWriter(&archived)
	if _, err = z.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	b, err = DecodeBackup(archived.Bytes())
	if err != nil {
		t.Fatalf("legacy backup rejected: %v", err)
	}
	plan, err := b.Plan(NewPaths(t.TempDir()), State{Settings: Settings{CertMode: CertModeManual}}, func(int, []string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if plan.State.Routing.Final != "direct" || plan.State.LiveRouting.Final != "direct" ||
		plan.State.ClientRouting.DisableRegional || len(plan.State.ClientRouting.Groups) != 0 || plan.State.ClientRouting.Final != "" ||
		plan.State.LiveClientRouting.DisableRegional || len(plan.State.LiveClientRouting.Groups) != 0 || plan.State.LiveClientRouting.Final != "" {
		t.Fatal("restore did not keep server routing and reset client routing")
	}
	if !bytes.Contains(plan.Client, []byte("ACL4SSR_ChinaDomain_singbox.srs")) || bytes.Contains(plan.Client, []byte("client:missing")) {
		t.Fatal("restored client subscription did not use the fixed template")
	}
}
