package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExpectedCorePortsIncludesControlPlanes(t *testing.T) {
	state := State{
		Settings: Settings{SingBoxAPIPort: 21104, ClashAPIPort: 29090},
		Live: []Inbound{
			{Kind: ProtoHysteria2, Port: 24443},
			{Kind: ProtoAnyTLS, Port: 24443},
		},
	}
	want := []int{24443, 24444, 21104, 29090}
	if got := ExpectedCorePorts(state, 24444); !reflect.DeepEqual(got, want) {
		t.Fatalf("ports = %v, want %v", got, want)
	}
}

func TestExplicitListenAddressIsPreserved(t *testing.T) {
	if got := ResolveListenAddr(Settings{ListenAddr: "127.0.0.1", Domain: "2001:db8::1"}); got != "127.0.0.1" {
		t.Fatalf("listen address = %q", got)
	}
	got := ResolveListenAddr(Settings{ListenAddr: "::", Domain: "example.com"})
	if SupportsDualStackBind() && got != "::" || !SupportsDualStackBind() && got != "0.0.0.0" {
		t.Fatalf("legacy automatic address not re-evaluated: %q", got)
	}
}

func TestPortIsAvailableDetectsIPv4Occupant(t *testing.T) {
	listener, err := listenIPv4ForTest()
	if err != nil {
		t.Skipf("IPv4 unavailable: %v", err)
	}
	defer listener.Close()
	port := listenerPort(t, listener)
	if PortIsAvailable(port, []string{"tcp"}) {
		t.Fatalf("IPv4-occupied port %d was reported available", port)
	}
}

func TestCertFileBackupRestoresMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "privkey.pem")
	backup := BackupCertFile(path)
	if err := os.WriteFile(path, []byte("new private key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := backup.Restore(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("new key survived rollback: %v", err)
	}
}

func TestCertFileBackupRestoresContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fullchain.pem")
	if err := os.WriteFile(path, []byte("old certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	backup := BackupCertFile(path)
	if err := os.WriteFile(path, []byte("new certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := backup.Restore(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "old certificate" {
		t.Fatalf("certificate = %q, %v", data, err)
	}
}
