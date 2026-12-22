package main

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/logging"
	"github.com/pion/transport/v5/vnet"
	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"
)

// Exercise real ICE, DTLS, SCTP and both game channels inside an isolated
// virtual WAN. No host interfaces, live accounts, DNS or public nodes.
func TestTwoRouters(t *testing.T) {
	open, strict := vnet.EndpointIndependent, vnet.EndpointAddrPortDependent
	cone := vnet.NATType{MappingBehavior: open, FilteringBehavior: open}
	restricted := vnet.NATType{MappingBehavior: open, FilteringBehavior: strict}
	symmetric := vnet.NATType{MappingBehavior: strict, FilteringBehavior: strict}
	for _, tc := range []struct {
		name        string
		left, right vnet.NATType
		want        string
	}{
		{"stable-mappings", cone, cone, "p2p4"},
		{"restricted-inbound", restricted, restricted, "p2p4"},
		{"one-destination-dependent", symmetric, cone, "p2p4"},
		{"two-destination-dependent", symmetric, symmetric, "fallback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			log := logging.NewDefaultLoggerFactory()
			log.Writer = io.Discard
			wan, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: "0.0.0.0/0", LoggerFactory: log})
			must(err)
			addClient := func(external, internal string, nat vnet.NATType) *vnet.Net {
				r, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: internal + "/24", StaticIPs: []string{external}, NATType: &nat, LoggerFactory: log})
				must(err)
				n, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{internal}})
				must(err)
				must(r.AddNet(n))
				must(wan.AddRouter(r))
				return n
			}
			left := addClient("198.51.100.21", "192.168.1.5", tc.left)
			right := addClient("198.51.100.33", "10.2.0.8", tc.right)
			const node = "192.0.2.10"
			public, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{node}})
			must(err)
			must(wan.AddNet(public))
			must(wan.Start())
			defer wan.Stop()
			s, err := public.ListenPacket("udp4", node+":3478")
			must(err)
			addr := net.ParseIP(node)
			server, err := turn.NewServer(turn.ServerConfig{
				Realm: "vnet.invalid", LoggerFactory: log,
				AuthHandler: func(r *turn.RequestAttributes) (string, []byte, bool) {
					return r.Username, turn.GenerateAuthKey(r.Username, r.Realm, "fixture"), r.Username == "tester"
				},
				PacketConnConfigs: []turn.PacketConnConfig{{PacketConn: s, PermissionHandler: func(_ net.Addr, remote net.IP) bool { return remote.Equal(addr) },
					RelayAddressGenerator: &turn.RelayAddressGeneratorPortRange{Address: node, RelayAddress: addr, MinPort: 49160, MaxPort: 49200, Net: public}}},
			})
			must(err)
			defer server.Close()
			ctx, stop := context.WithTimeout(context.Background(), 12*time.Second)
			defer stop()
			makePeer := func(n *vnet.Net, lead bool) *peerLink {
				settings := webrtc.SettingEngine{LoggerFactory: log}
				settings.SetNet(n)
				settings.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
				servers := directSettings(&settings, []webrtc.ICEServer{{URLs: []string{"turn:" + node + ":3478?transport=udp"}, Username: "tester", Credential: "fixture"}})
				servers[len(servers)-1].URLs = []string{"stun:" + node + ":3478"}
				api := webrtc.NewAPI(webrtc.WithSettingEngine(settings))
				pc, err := api.NewPeerConnection(webrtc.Configuration{ICEServers: servers})
				must(err)
				life, cancel := context.WithCancelCause(ctx)
				l := &peerLink{ctx: life, cancel: cancel, pc: pc, lead: lead, direct: true, channels: make(map[string]*webrtc.DataChannel), ready: make(map[string]bool), events: make(chan linkEvent, 10)}
				pc.OnDataChannel(l.acceptChannel)
				return l
			}
			a, b := makePeer(left, true), makePeer(right, false)
			defer a.pc.Close()
			defer b.pc.Close()
			f := false
			z := uint16(0)
			control, err := a.pc.CreateDataChannel(controlLabel, nil)
			must(err)
			a.acceptChannel(control)
			frames, err := a.pc.CreateDataChannel(datagramLabel, &webrtc.DataChannelInit{Ordered: &f, MaxRetransmits: &z})
			must(err)
			a.acceptChannel(frames)
			send := func(from, to *peerLink, d webrtc.SessionDescription) {
				done := webrtc.GatheringCompletePromise(from.pc)
				must(from.pc.SetLocalDescription(d))
				select {
				case <-done:
				case <-ctx.Done():
					t.Fatal("ICE gathering timed out")
				}
				must(to.pc.SetRemoteDescription(*from.pc.LocalDescription()))
			}
			offer, err := a.pc.CreateOffer(nil)
			must(err)
			send(a, b, offer)
			answer, err := b.pc.CreateAnswer(nil)
			must(err)
			send(b, a, answer)
			for _, peer := range []*peerLink{a, b} {
				if got := await(t, peer, "connected").Route; got != tc.want {
					t.Fatalf("got %s, expected %s", got, tc.want)
				}
			}
			checkBothChannels(t, a, b)
		})
	}
}
