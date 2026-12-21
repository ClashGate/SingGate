package config

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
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
	if e != nil || len(plan.Added) != 1 || plan.State.Live[0].Password == secret || plan.State.Live[0].Password == "" || plan.State.Settings != local.Settings {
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
