//go:build !darwin && !windows

package main

import (
	"context"
	"net"
)

func listenReturnPort(_ context.Context, _ bool) (*net.UDPConn, error) {
	return net.ListenUDP("udp4", loop(clientUDP))
}
