package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// The ports are the constants exported by the 3.8.6.6 controllers.
	serverTCP               = 17511
	serverUDP               = 17477
	clientUDP               = 17478
	packetControl      byte = 1
	packetTCP          byte = 2
	packetPing         byte = 3
	packetPong         byte = 4
	packetServerOnline byte = 5
	packetTick         byte = 6
)

func loop(port int) *net.UDPAddr { return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port} }
func localhost(port int) string  { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// Each process is connected to its own original LAN controller, never an
// address supplied by a peer. Preserve TCP's ordered bytes and UDP boundaries.
type tunnel struct {
	round          uint32
	gameClosed     chan struct{}
	link           *peerLink
	guard          sync.Mutex
	tcp            *net.TCPConn
	listener       *net.TCPListener
	udp            *net.UDPConn
	source, target *net.UDPAddr
	stopped        bool
	incoming       frameReader
	filtered       atomic.Uint64
}

func newTunnel(l *peerLink, round uint32) *tunnel {
	return &tunnel{link: l, round: round, gameClosed: make(chan struct{}, 1)}
}
func (p *tunnel) disconnected() {
	p.guard.Lock()
	defer p.guard.Unlock()
	if p.stopped {
		return
	}
	select {
	case p.gameClosed <- struct{}{}:
	default:
	}
}

func (p *tunnel) stop() {
	p.guard.Lock()
	defer p.guard.Unlock()
	p.stopped = true
	if p.listener != nil {
		p.listener.Close()
	}
	if p.tcp != nil {
		// The desktop LAN listener always owns the same port and AIR does
		// not request SO_REUSEADDR on macOS. Once the room has closed, reset
		// only our obsolete loopback connection so 17511 can bind again.
		// The live WebRTC session and the guest's AIR socket stay separate.
		if p.link.lead {
			_ = p.tcp.SetLinger(0)
		}
		p.tcp.Close()
	}
	if p.udp != nil {
		p.udp.Close()
	}
}

func (p *tunnel) startServer(ctx context.Context, cotest bool) error {
	if p.udp != nil || !p.link.lead {
		return errLink
	}
	u, err := listenReturnPort(ctx, cotest)
	if err != nil {
		return errors.New("游戏端口 17478 已占用，请关闭其他游戏窗口再重试")
	}
	p.udp = u
	p.target = loop(serverUDP)
	p.source = p.target
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "tcp4", localhost(serverTCP))
	if err != nil {
		return errors.New("未连接到本机游戏房间，请确认旧版游戏已经关闭")
	}
	p.attach(c.(*net.TCPConn))
	go p.readUDP()
	packet := make([]byte, 5)
	packet[0] = packetServerOnline
	binary.BigEndian.PutUint32(packet[1:], p.round)
	return p.link.writePeer(controlLabel, packet)
}
func (p *tunnel) startClient(cotest bool) (int, int, error) {
	if p.udp != nil || p.link.lead {
		return 0, 0, errors.New("原版房间已存在，请重新准备")
	}
	u, err := net.ListenUDP("udp4", loop(0))
	if err != nil {
		if cotest {
			return 0, 0, err
		}
		return 0, 0, errors.New("无法打开本机 UDP，请检查网络权限")
	}
	p.udp = u
	p.target = loop(clientUDP)
	p.source = loop(clientUDP)
	// The automated dual-machine check can run on a single Mac. In that
	// check only, deliver to another address on this same computer, so the two
	// independent game sessions can share the original fixed client port.
	if cotest {
		ip := sameMachineAddress()
		if ip == nil {
			return 0, 0, errors.New("local test requires a second IPv4 address")
		}
		p.target = &net.UDPAddr{IP: ip, Port: clientUDP}
	}
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: loop(0).IP})
	if err != nil {
		if cotest {
			return 0, 0, err
		}
		return 0, 0, errors.New("无法打开本机 TCP，请检查网络权限")
	}
	p.listener = l
	go func() {
		_ = l.SetDeadline(time.Now().Add(12 * time.Second))
		c, err := l.AcceptTCP()
		if err != nil {
			p.disconnected()
			return
		}
		l.Close()
		p.attach(c)
	}()
	go p.readUDP()
	return l.Addr().(*net.TCPAddr).Port, u.LocalAddr().(*net.UDPAddr).Port, nil
}
func (p *tunnel) attach(c *net.TCPConn) {
	p.guard.Lock()
	defer p.guard.Unlock()
	if p.stopped {
		c.Close()
		return
	}
	_ = c.SetNoDelay(true)
	p.tcp = c
	go func() {
		buf := make([]byte, maxMessage)
		buf[0] = packetTCP
		binary.BigEndian.PutUint32(buf[1:], p.round)
		for {
			n, e := c.Read(buf[5:])
			if n > 0 {
				if w := p.link.writePeer(controlLabel, buf[:n+5]); w != nil {
					p.link.cancel(w)
					return
				}
			}
			if e != nil {
				p.disconnected()
				return
			}
		}
	}()
}
func (p *tunnel) recvTCP(b []byte) error {
	p.guard.Lock()
	conn := p.tcp
	p.guard.Unlock()
	if conn == nil || len(b) == 0 {
		return errLink
	}
	_ = conn.SetWriteDeadline(time.Now().Add(1500 * time.Millisecond))
	if n, e := conn.Write(b); e != nil || n != len(b) {
		return errLink
	}
	return nil
}
func (p *tunnel) readUDP() {
	b := make([]byte, maxPayload+1)
	var writer frameWriter
	var state snapshotGuard
	for {
		n, src, e := p.udp.ReadFromUDP(b)
		if e != nil {
			return
		}
		if !src.IP.IsLoopback() || src.Port != p.source.Port || n == 0 || n > maxPayload {
			continue
		}
		observePacket("tx", p.round, b[:n])
		if p.link.lead && state.obsolete(b[:n]) {
			p.filtered.Add(1)
			observePacket("skip", p.round, b[:n])
			continue
		}
		if err := p.link.writePeer(datagramLabel, writer.encode(p.round, b[:n])); err != nil {
			p.link.cancel(err)
			return
		}
	}
}
func (p *tunnel) recvUDP(b []byte) error {
	if p.udp == nil || len(b) == 0 || len(b) > maxDatagram {
		return errLink
	}
	observePacket("rx", p.round, b)
	if _, e := p.udp.WriteToUDP(b, p.target); e != nil {
		return errLink
	}
	return nil
}
func sameMachineAddress() net.IP {
	list, _ := net.Interfaces()
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ip, _, e := net.ParseCIDR(a.String()); e == nil && ip.To4() != nil && ip.IsPrivate() {
				return ip.To4()
			}
		}
	}
	return nil
}
