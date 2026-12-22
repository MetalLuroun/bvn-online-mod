package main

import (
	"context"
	"net"
	"net/netip"
	"sort"
	"time"

	"github.com/pion/stun/v4"
)

// Addresses are fixed by the build. No peer or UI command can specify a
// destination. Binding requests contain just a header and fresh transaction ID.
var probeHosts = [2]string{"stun.chat.bilibili.com:3478", "stun.cloudflare.com:3478"}

const probeCount = 3

type probeNode struct {
	IP       string `json:"ip,omitempty"`
	Port     int    `json:"port,omitempty"`
	Sent     int    `json:"sent"`
	Received int    `json:"received"`
	Median   int    `json:"median"`
	Spread   int    `json:"spread"`
	Changed  bool   `json:"changed,omitempty"`
}
type probeReport struct {
	Nodes     [2]probeNode `json:"nodes"`
	LocalPort int          `json:"localPort"`
	NAT       string       `json:"nat"`
	IPv6      bool         `json:"ipv6"`
}

func publicAddress(ip netip.Addr) bool {
	if !usableIP(ip) || ip.IsPrivate() {
		return false
	}
	if ip.Is4() {
		b := ip.As4()
		if b[0] == 100 && b[1]&0xc0 == 64 || b[0] == 198 && b[1]&0xfe == 18 {
			return false
		}
	}
	return true
}

func resolveProbes(ctx context.Context) [2]netip.AddrPort {
	var endpoints [2]netip.AddrPort
	type result struct {
		index int
		addr  netip.AddrPort
	}
	results := make(chan result, 2)
	for i, host := range probeHosts {
		go func() {
			addr := netip.AddrPort{}
			name, _, _ := net.SplitHostPort(host)
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", name)
			if err == nil {
				for _, ip := range ips {
					if publicAddress(ip.Unmap()) {
						addr = netip.AddrPortFrom(ip.Unmap(), 3478)
						break
					}
				}
			}
			results <- result{i, addr}
		}()
	}
	for range endpoints {
		select {
		case <-ctx.Done():
			return endpoints
		case r := <-results:
			endpoints[r.index] = r.addr
		}
	}
	return endpoints
}

func diagnose(ctx context.Context) probeReport {
	dns, cancel := context.WithTimeout(ctx, 1400*time.Millisecond)
	endpoints := resolveProbes(dns)
	cancel()
	return probeEndpoints(ctx, endpoints, 850*time.Millisecond)
}

func localAddresses() []netip.Addr {
	var list []netip.Addr
	ifs, _ := net.Interfaces()
	for _, nic := range ifs {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := nic.Addrs()
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				list = append(list, p.Addr().Unmap())
			}
		}
	}
	return list
}

// One socket, three paired samples, two different destinations. Do not mix
// RTTs from different sites into the variation. This measures mapping, not
// filtering, hairpin support, or a guaranteed ability to connect to a peer.
func probeEndpoints(ctx context.Context, endpoints [2]netip.AddrPort, timeout time.Duration) probeReport {
	local := localAddresses()
	out := probeReport{NAT: "blocked"}
	for _, ip := range local {
		if ip.Is6() && publicAddress(ip) {
			out.IPv6 = true
		}
	}
	if !endpoints[0].IsValid() && !endpoints[1].IsValid() {
		out.NAT = "dns"
		return out
	}
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		out.NAT = "socket"
		return out
	}
	defer sock.Close()
	stop := context.AfterFunc(ctx, func() { _ = sock.Close() })
	defer stop()
	out.LocalPort = sock.LocalAddr().(*net.UDPAddr).Port
	var samples [2][]int
	var buf [1500]byte
	for round := 0; round < probeCount && ctx.Err() == nil; round++ {
		start := time.Now()
		var tx [2][stun.TransactionIDSize]byte
		var pending [2]bool
		for i, dst := range endpoints {
			if !dst.IsValid() {
				continue
			}
			req, e := stun.Build(stun.TransactionID, stun.BindingRequest)
			if e != nil {
				continue
			}
			tx[i] = req.TransactionID
			out.Nodes[i].Sent++
			_, e = sock.WriteToUDPAddrPort(req.Raw, dst)
			pending[i] = e == nil
		}
		_ = sock.SetReadDeadline(start.Add(timeout))
		for pending[0] || pending[1] {
			n, from, e := sock.ReadFromUDPAddrPort(buf[:])
			if e != nil {
				break
			}
			elapsed := int(time.Since(start).Round(time.Millisecond).Milliseconds())
			if n < 20 || !stun.IsMessage(buf[:n]) {
				continue
			}
			var m stun.Message
			if stun.Decode(buf[:n], &m) != nil || m.Type != stun.BindingSuccess {
				continue
			}
			for i, dst := range endpoints {
				if !pending[i] || from != dst || m.TransactionID != tx[i] {
					continue
				}
				var mapped stun.XORMappedAddress
				if mapped.GetFrom(&m) != nil || mapped.Port < 1 || mapped.Port > 65535 {
					continue
				}
				ip, ok := netip.AddrFromSlice(mapped.IP)
				if !ok || !ip.Unmap().Is4() || !publicAddress(ip.Unmap()) {
					continue
				}
				node := &out.Nodes[i]
				observed := ip.Unmap().String()
				if node.Received > 0 && (node.IP != observed || node.Port != mapped.Port) {
					node.Changed = true
				}
				node.IP, node.Port = observed, mapped.Port
				node.Received++
				samples[i] = append(samples[i], elapsed)
				pending[i] = false
			}
		}
		if round+1 < probeCount {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(70 * time.Millisecond):
			}
		}
	}
	for i, v := range samples {
		if n := len(v); n > 0 {
			sort.Ints(v)
			out.Nodes[i].Median = (v[(n-1)/2] + v[n/2]) / 2
			out.Nodes[i].Spread = v[n-1] - v[0]
		}
	}
	out.NAT = mapping(out, local, endpoints[0].Addr() != endpoints[1].Addr())
	return out
}

func mapping(out probeReport, local []netip.Addr, distinct bool) string {
	a, b := out.Nodes[0], out.Nodes[1]
	switch {
	case a.Changed || b.Changed:
		return "variable"
	case a.Received == 0 && b.Received == 0:
		return "blocked"
	case !distinct || a.Received == 0 || b.Received == 0:
		return "single"
	case a.Received < 2 || b.Received < 2:
		return "thin"
	case a.IP != b.IP:
		return "egress"
	case a.Port != b.Port:
		return "dependent"
	}
	for _, ip := range local {
		if ip.String() == a.IP && a.Port == out.LocalPort {
			return "public"
		}
	}
	return "stable"
}
