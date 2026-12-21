//go:build !linux

package config

import (
	"os"
	"testing"
)

func TestCoreListeningPortsDoesNotClaimAnotherProcessListener(t *testing.T) {
	listener, err := listenIPv4ForTest()
	if err != nil {
		t.Skipf("IPv4 unavailable: %v", err)
	}
	defer listener.Close()
	port := listenerPort(t, listener)
	if got := CoreListeningPorts(os.Getpid()); got[port] {
		t.Fatalf("host-wide listener on port %d was attributed to the core", port)
	}
}
