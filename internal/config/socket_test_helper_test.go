package config

import (
	"fmt"
	"net"
	"strconv"
	"testing"
)

func listenIPv4ForTest() (net.Listener, error) {
	return net.Listen("tcp4", "0.0.0.0:0")
}

func listenerPort(t *testing.T, listener net.Listener) int {
	t.Helper()
	_, raw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port == 0 {
		t.Fatal(fmt.Sprintf("invalid test port %q", raw))
	}
	return port
}
