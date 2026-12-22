package main

import (
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"
)

// A small capability exchange precedes gathering. Only these markers are
// forwarded in the first offer/answer slot. Neither marker contains addresses.
// A missing or malformed marker is an error, never implicit consent.
const (
	requestDirect = "dvn-route/1 p2p"
	requestRelay  = "dvn-route/1 relay"
)

func (l *peerLink) announce() error {
	body := requestRelay
	if l.preferDirect {
		body = requestDirect
	}
	typ := "answer"
	if l.lead {
		typ = "offer"
	}
	return l.write(map[string]any{"t": "signal", "value": map[string]string{"type": typ, "sdp": body}})
}

func (l *peerLink) agree(peer string) error {
	if peer != requestDirect && peer != requestRelay {
		return errPair
	}
	l.direct = l.preferDirect && peer == requestDirect
	l.mixed = l.preferDirect != (peer == requestDirect)
	if !l.lead {
		if err := l.announce(); err != nil {
			return err
		}
	}
	mode := "relay"
	if l.mixed {
		mode = "mixed"
	}
	if l.direct {
		mode = "checking"
	}
	l.emit(linkEvent{Kind: "negotiating", Room: l.code, Route: mode})
	if err := l.setup(l.servers); err != nil {
		return err
	}
	if l.lead {
		return l.localDescription(true)
	}
	return nil
}

// Only on mutual opt-in. Keep both TURN transports available in the same
// ICE checklist so a failed direct check needs no new room or game session.
func directSettings(settings *webrtc.SettingEngine, servers []webrtc.ICEServer) []webrtc.ICEServer {
	settings.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6, webrtc.NetworkTypeTCP4})
	settings.SetIPFilter(func(ip net.IP) bool {
		a, ok := netip.AddrFromSlice(ip)
		return ok && usableIP(a.Unmap())
	})
	settings.SetSTUNGatherTimeout(1500 * time.Millisecond)
	settings.SetRelayAcceptanceMinWait(1400 * time.Millisecond)
	return append(servers, webrtc.ICEServer{URLs: []string{"stun:" + probeHosts[0], "stun:" + probeHosts[1]}})
}

func usableIP(ip netip.Addr) bool {
	return ip.IsGlobalUnicast() && ip.Zone() == "" && !ip.Is4In6() && (!ip.Is4() || ip.As4()[0] != 0 && ip.As4()[0] < 224)
}

// Validate the same parsed candidate objects that WebRTC consumes. No DNS,
// link-local, loopback, service ports or arbitrary relay endpoints. Even in
// direct mode, a TURN allocation has to belong to our configured relay.
func (s *serverProfile) validCandidate(raw string, direct bool) bool {
	c, err := ice.UnmarshalCandidate(raw)
	if err != nil || !c.NetworkType().IsUDP() || c.Port() < 1024 || c.Port() > 65535 {
		return false
	}
	addr, err := netip.ParseAddr(c.Address())
	if err != nil || !usableIP(addr) {
		return false
	}
	if rel := c.RelatedAddress(); rel != nil && rel.Address != "" {
		ip, err := netip.ParseAddr(rel.Address)
		if err != nil || !ip.IsUnspecified() && (!direct || !usableIP(ip)) {
			return false
		}
	}
	switch c.Type() {
	case ice.CandidateTypeRelay:
		return s.allowedRelay(c.Address()) && c.Port() >= 49160 && c.Port() <= 49200
	case ice.CandidateTypeHost, ice.CandidateTypeServerReflexive:
		return direct
	}
	return false
}

func (s *serverProfile) validDescription(raw string, direct bool) bool {
	if len(raw) > 14000 || strings.ContainsRune(raw, '\x00') {
		return false
	}
	var d sdp.SessionDescription
	if d.Unmarshal([]byte(raw)) != nil || len(d.MediaDescriptions) != 1 {
		return false
	}
	md := d.MediaDescriptions[0]
	if md.MediaName.Media != "application" {
		return false
	}
	for _, a := range d.Attributes {
		if a.Key == "candidate" {
			return false
		}
	}
	n := 0
	for _, a := range md.Attributes {
		if a.Key != "candidate" {
			continue
		}
		if !s.validCandidate(a.Value, direct) {
			return false
		}
		n++
	}
	return n > 0 && n <= 40
}

// Classify the actual selected pair. A single relayed leg already uses TURN.
// Never include peer IPs or raw SDP in a UI event or in diagnostic logs.
func selectedRoute(pair *webrtc.ICECandidatePair, direct, mixed bool) (string, error) {
	if pair == nil || pair.Local == nil || pair.Remote == nil {
		return "", errPair
	}
	a, b := pair.Local, pair.Remote
	lr, rr := a.Typ == webrtc.ICECandidateTypeRelay, b.Typ == webrtc.ICECandidateTypeRelay
	if !direct {
		if !lr || !rr {
			return "", errPair
		}
		if mixed {
			return "mixed", nil
		}
		return "relay", nil
	}
	if lr || rr {
		return "fallback", nil
	}
	x, ex := netip.ParseAddr(a.Address)
	y, ey := netip.ParseAddr(b.Address)
	if ex != nil || ey != nil || !usableIP(x) || !usableIP(y) {
		return "", errPair
	}
	if x.IsPrivate() && y.IsPrivate() && a.Typ == webrtc.ICECandidateTypeHost && b.Typ == webrtc.ICECandidateTypeHost {
		return "local", nil
	}
	if x.Is6() && y.Is6() {
		return "p2p6", nil
	}
	return "p2p4", nil
}

func (l *peerLink) selectedRoute() (string, error) {
	pair, e := l.pc.SCTP().Transport().ICETransport().GetSelectedCandidatePair()
	if e != nil {
		return "", errPair
	}
	return selectedRoute(pair, l.direct, l.mixed)
}
