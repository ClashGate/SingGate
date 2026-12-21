package config

import (
	"testing"
)

func TestCoreListeningPortsRequiresCorePID(t *testing.T) {
	listener, err := listenIPv4ForTest()
	if err != nil {
		t.Skipf("IPv4 unavailable: %v", err)
	}
	defer listener.Close()
	port := listenerPort(t, listener)
	if got := CoreListeningPorts(0); got[port] {
		t.Fatalf("another process's listener on port %d was attributed to the core", port)
	}
}
