package main

import (
	"context"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/pion/stun/v4"
)

func TestMappingEvidence(t *testing.T) {
	a := probeNode{IP: "203.0.113.1", Port: 31951, Received: 3}
	b := a
	b.Port++
	c := a
	c.IP = "203.0.113.2"
	d := a
	d.Changed = true
	for _, test := range []struct {
		first, second    probeNode
		distinct, atHost bool
		want             string
	}{
		{a, a, true, false, "stable"}, {a, b, true, false, "dependent"}, {a, c, true, false, "egress"},
		{d, b, true, false, "variable"}, {a, a, false, false, "single"}, {a, a, true, true, "public"},
		{a, probeNode{}, true, false, "single"}, {probeNode{}, probeNode{}, true, false, "blocked"},
	} {
		out := probeReport{Nodes: [2]probeNode{test.first, test.second}, LocalPort: a.Port}
		var local []netip.Addr
		if test.atHost {
			local = []netip.Addr{netip.MustParseAddr(a.IP)}
		}
		if got := mapping(out, local, test.distinct); got != test.want {
			t.Fatalf("mapping %s expected %s", got, test.want)
		}
	}
}

// Simulate a dropped packet and unrelated transactions. Count only matched
// responses. Every query to either node must originate on the same UDP port.
func TestSameSocketSTUN(t *testing.T) {
	var servers [2]netip.AddrPort
	ports := make(chan int, 6)
	for i := range servers {
		ip := net.IPv4(127, 0, 0, 1)
		s, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		servers[i] = s.LocalAddr().(*net.UDPAddr).AddrPort()
		go func() {
			var buf [1000]byte
			for j := 0; j < probeCount; j++ {
				n, peer, err := s.ReadFromUDP(buf[:])
				if err != nil {
					return
				}
				ports <- peer.Port
				var m stun.Message
				if n != 20 || stun.Decode(buf[:n], &m) != nil || m.Type != stun.BindingRequest {
					return
				}
				mapped := stun.XORMappedAddress{IP: net.IPv4(203, 0, 113, 5), Port: 33122 + i}
				bad := stun.MustBuild(stun.TransactionID, stun.BindingSuccess, mapped)
				_, _ = s.WriteToUDP(bad.Raw, peer)
				if i == 1 && j == 0 {
					continue
				}
				reply := stun.MustBuild(stun.NewTransactionIDSetter(m.TransactionID), stun.BindingSuccess, mapped)
				_, _ = s.WriteToUDP(reply.Raw, peer)
			}
		}()
	}
	out := probeEndpoints(context.Background(), servers, 100*time.Millisecond)
	if out.Nodes[0].Received != 3 || out.Nodes[1].Received != 2 || out.Nodes[0].Port != 33122 || out.Nodes[1].Port != 33123 || out.NAT != "single" {
		t.Fatal("incorrect measurement from simulated responders")
	}
	if len(ports) != 6 {
		t.Fatal("incomplete probe")
	}
	for range 6 {
		if <-ports != out.LocalPort {
			t.Fatal("changed UDP port")
		}
	}
}

func TestProbeCancellation(t *testing.T) {
	ctx, c := context.WithCancel(context.Background())
	c()
	start := time.Now()
	out := probeEndpoints(ctx, [2]netip.AddrPort{netip.MustParseAddrPort("127.0.0.1:32110")}, time.Second)
	if time.Since(start) > time.Second || out.Nodes[0].Sent > 0 {
		t.Fatal("probe ignored cancel")
	}
	if got := probeEndpoints(ctx, [2]netip.AddrPort{}, time.Second); got.NAT != "dns" {
		t.Fatal("DNS failure misreported")
	}
}

func TestDiagnosticsStayLocal(t *testing.T) {
	for _, incoming := range []message{{T: "probe"}, {T: "cancelProbe"}, {T: "online"}, {T: "stats"}} {
		if _, ok := selection(incoming, true); ok {
			t.Fatal("local command exported")
		}
	}
	m, ok := selection(message{T: "phase", Step: "start", P2P: true, Route: "local", Probe: &probeReport{NAT: "stable"}}, true)
	if !ok || m.Probe != nil || m.P2P || m.Route != "" {
		t.Fatal("local report leaked into protocol")
	}
}

func TestLiveDiagnostics(t *testing.T) {
	if os.Getenv("DVN_P2P_TEST") != "1" {
		t.Skip("STUN opt-in required")
	}
	ctx, c := context.WithTimeout(context.Background(), 6*time.Second)
	defer c()
	r := diagnose(ctx)
	t.Log("mapping", r.NAT, "IPv6 interface", r.IPv6)
	n := 0
	for i, v := range r.Nodes {
		t.Logf("node %d replies %d/%d median %d ms spread %d ms", i+1, v.Received, v.Sent, v.Median, v.Spread)
		n += v.Received
	}
	if n == 0 {
		t.Fatal("no live UDP response")
	}
}
