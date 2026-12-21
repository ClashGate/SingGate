//go:build linux

package config

import (
	"context"
	"net"
	"syscall"
)

func dualStackSocketControl(_, _ string, raw syscall.RawConn) error {
	var controlErr error
	if err := raw.Control(func(fd uintptr) {
		controlErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_V6ONLY, 0)
	}); err != nil {
		return err
	}
	return controlErr
}

func SupportsDualStackBind() bool {
	if !SupportsIPv6Bind() {
		return false
	}
	listenConfig := net.ListenConfig{Control: dualStackSocketControl}
	listener, err := listenConfig.Listen(context.Background(), "tcp6", "[::]:0")
	if err != nil {
		return false
	}
	_ = listener.Close()
	packet, err := listenConfig.ListenPacket(context.Background(), "udp6", "[::]:0")
	if err != nil {
		return false
	}
	_ = packet.Close()
	return true
}
