package main

import (
	"context"
	"net"
	"syscall"
)

func listenReturnPort(ctx context.Context, cotest bool) (*net.UDPConn, error) {
	if !cotest {
		return net.ListenUDP("udp4", loop(clientUDP))
	}
	conf := net.ListenConfig{Control: func(network, address string, raw syscall.RawConn) error {
		var opt error
		err := raw.Control(func(fd uintptr) {
			opt = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		})
		if err != nil {
			return err
		}
		return opt
	}}
	c, err := conf.ListenPacket(ctx, "udp4", localhost(clientUDP))
	if err != nil {
		return nil, err
	}
	return c.(*net.UDPConn), nil
}
