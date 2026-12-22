package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestTwoLocalGamesOverTURN(t *testing.T) {
	if os.Getenv("DVN_RELAY_TEST") != "1" || runtime.GOOS != "darwin" {
		t.Skip("local two-socket test")
	}
	data := os.Getenv("DVN_INVITE")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	type seat struct {
		in, out chan message
		exit    chan error
	}
	open := func(code string) seat {
		s := seat{make(chan message, 32), make(chan message, 96), make(chan error, 1)}
		go func() {
			s.exit <- runRoom(ctx, roomOptions{invite: string(data), build: defaultBuild, code: code, sameHost: true}, s.in, func(m message) { s.out <- m })
		}()
		return s
	}
	wait := func(s seat, kind string) message {
		t.Helper()
		for {
			select {
			case m := <-s.out:
				if m.T == kind {
					return m
				}
			case e := <-s.exit:
				t.Fatal("session ended", kind, e)
			case <-ctx.Done():
				t.Fatal("timeout", kind)
			}
		}
	}
	a := open("")
	b := open(wait(a, "room").Code)
	wait(a, "online")
	wait(b, "online")
	a.in <- message{T: "phase", Step: "start"}
	if got := wait(b, "phase"); got.Step != "start" {
		t.Fatal(got)
	}
	lead, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: loop(0).IP, Port: serverTCP})
	if e != nil {
		t.Fatal(e)
	}
	defer lead.Close()
	host, e := net.ListenUDP("udp4", loop(serverUDP))
	if e != nil {
		t.Fatal(e)
	}
	defer host.Close()
	guest, e := net.ListenUDP("udp4", &net.UDPAddr{Port: clientUDP})
	if e != nil {
		t.Fatal(e)
	}
	defer guest.Close()
	a.in <- message{T: "phase", Step: "server"}
	b.in <- message{T: "phase", Step: "client"}
	ports := wait(b, "dial")
	if m := wait(a, "phase"); m.Step != "client" {
		t.Fatal(m)
	}
	rules := message{T: "phase", Step: "rules", HP: 2, Zoom: 60, Seconds: -1, Qi: 100, Flags: 42}
	a.in <- rules
	if m := wait(b, "phase"); m != rules {
		t.Fatal("room rules changed", m)
	}
	_ = lead.SetDeadline(time.Now().Add(4 * time.Second))
	h, e := lead.AcceptTCP()
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	g, e := net.DialTimeout("tcp4", localhost(ports.TCP), 3*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer g.Close()
	limit := time.Now().Add(8 * time.Second)
	h.SetDeadline(limit)
	g.SetDeadline(limit)
	buf := make([]byte, 2048)
	for _, s := range []struct{ from, to net.Conn }{{g, h}, {h, g}} {
		body := []byte("game-start")
		if _, e = s.from.Write(body); e != nil {
			t.Fatal(e)
		}
		if _, e = io.ReadFull(s.to, buf[:len(body)]); e != nil || !bytes.Equal(buf[:len(body)], body) {
			t.Fatal(e)
		}
	}
	t.Log("TCP control path OK")
	host.SetDeadline(limit)
	guest.SetDeadline(limit)
	start := time.Now()
	input := []byte{2, 8, 0, 44, 0, 2}
	state := []byte{2, 9, 0, 44, 0, 2, 0, 1}
	if _, e = guest.WriteToUDP(input, loop(ports.UDP)); e != nil {
		t.Fatal(e)
	}
	n, _, e := host.ReadFromUDP(buf)
	if e != nil || !bytes.Equal(buf[:n], input) {
		t.Fatal("server input", e)
	}
	if _, e = host.WriteToUDP(state, loop(clientUDP)); e != nil {
		t.Fatal(e)
	}
	n, _, e = guest.ReadFromUDP(buf)
	if e != nil || !bytes.Equal(buf[:n], state) {
		t.Fatal("client update", e)
	}
	t.Log("UDP round trip through native adapters", time.Since(start))
	for f := uint32(1); f <= 40; f++ {
		m := message{T: "tick", Seq: 1<<20 | f, Pads: (f * 731) & 0xfffff}
		a.in <- m
		if got := wait(b, "tick"); got != m {
			t.Fatal("out of order or changed inputs", got)
		}
	}
	a.in <- message{T: "phase", Step: "return"}
	if m := wait(b, "phase"); m.Step != "return" {
		t.Fatal(m)
	}
	// The real LAN clients must both process the return before their own
	// TCP sockets close, otherwise a disconnect dialog grabs keyboard focus.
	for _, c := range []net.Conn{h, g} {
		_ = c.SetReadDeadline(time.Now().Add(120 * time.Millisecond))
		if _, e := c.Read(buf); !os.IsTimeout(e) {
			t.Fatal("early socket shutdown", e)
		}
	}
	for _, s := range []seat{a, b} {
		s.in <- message{T: "phase", Step: "back"}
	}
	wait(a, "detached")
	wait(b, "detached")
	t.Log("both local controllers acknowledged before detaching")
	a.in <- message{T: "leave"}
	if err := <-a.exit; err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.exit:
	case <-time.After(4 * time.Second):
		t.Fatal("peer remained connected")
	}
}
