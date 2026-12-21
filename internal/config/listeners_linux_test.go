//go:build linux

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProcListenersRequireSocketOwnership(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "tcp")
	content := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"   0: 0100007F:5F97 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 101 1 0000000000000000 100 0 0 10 0\n" +
		"   1: 0100007F:5F98 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 102 1 0000000000000000 100 0 0 10 0\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	ports := map[int]bool{}
	readProcListeners(path, "tcp", map[string]bool{"101": true}, ports)
	if !ports[24471] || ports[24472] {
		t.Fatalf("incorrect owned ports: %v", ports)
	}
	ports = map[int]bool{}
	readProcListeners(path, "tcp", map[string]bool{}, ports)
	if len(ports) != 0 {
		t.Fatalf("missing ownership became healthy: %v", ports)
	}
}

func TestCoreListeningPortsRejectsInvalidPID(t *testing.T) {
	if ports := linuxCoreListeningPorts(0); len(ports) != 0 {
		t.Fatalf("invalid PID returned listeners: %v", ports)
	}
}
