package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func testSDP(candidates string) string {
	return "v=0\r\no=- 0 0 IN IP4 0.0.0.0\r\ns=-\r\nt=0 0\r\nm=application 9 UDP/DTLS/SCTP webrtc-datachannel\r\n" + strings.TrimRight(candidates, "\r\n") + "\r\n"
}

func TestDirectGuards(t *testing.T) {
	valid := "a=candidate:321 1 udp 211 192.168.2.31 42932 typ host\r\n"
	peer := "a=candidate:123 1 udp 211 203.0.113.4 51893 typ srflx raddr 0.0.0.0 rport 9\r\n"
	ip6 := strings.Replace(valid, "192.168.2.31", "2001:db8::52", 1)
	if !(*serverProfile)(nil).validDescription(testSDP(valid+peer+ip6), true) || (*serverProfile)(nil).validDescription(testSDP(valid), false) {
		t.Fatal("candidate policy mismatch")
	}
	for _, ip := range []string{"0.0.0.0", "::1", "127.0.0.1", "::ffff:127.0.0.1", "169.254.20.2", "ff02::1", "224.0.1.2", "255.255.255.255", "local.test", "10.0.0.1:80"} {
		if (*serverProfile)(nil).validDescription(testSDP(valid+strings.Replace(valid, "192.168.2.31", ip, 1)), true) {
			t.Fatal("invalid target", ip)
		}
	}
	for _, bad := range []string{"", strings.Repeat(valid, 41), strings.Replace(valid, "42932", "443", 1), strings.Replace(valid, "host", "relay", 1), strings.Replace(valid, "host", "prflx", 1), strings.Replace(valid, "udp", "tcp", 1)} {
		if (*serverProfile)(nil).validDescription(testSDP(bad), true) {
			t.Fatal("unexpected candidate accepted")
		}
	}
	for _, s := range []string{"", testSDP(valid), requestDirect + " ", requestRelay + "\n"} {
		if l := new(peerLink); l.agree(s) == nil {
			t.Fatal("unexpected preference accepted")
		}
	}
}

func TestPathClassification(t *testing.T) {
	h := &webrtc.ICECandidate{Typ: webrtc.ICECandidateTypeHost, Address: "192.168.1.2"}
	r := &webrtc.ICECandidate{Typ: webrtc.ICECandidateTypeRelay, Address: "192.0.2.1"}
	v := &webrtc.ICECandidate{Typ: webrtc.ICECandidateTypeHost, Address: "2001:db8::1"}
	p := &webrtc.ICECandidate{Typ: webrtc.ICECandidateTypePrflx, Address: "203.0.113.10"}
	for _, tc := range []struct {
		a, b          *webrtc.ICECandidate
		direct, mixed bool
		want          string
	}{
		{h, h, true, false, "local"}, {h, p, true, false, "p2p4"}, {v, v, true, false, "p2p6"},
		{r, r, true, false, "fallback"}, {p, r, true, false, "fallback"}, {r, r, false, true, "mixed"},
		{h, h, false, false, ""}, {p, r, false, true, ""}, {r, r, false, false, "relay"},
	} {
		got, err := selectedRoute(&webrtc.ICECandidatePair{Local: tc.a, Remote: tc.b}, tc.direct, tc.mixed)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Fatal("unexpected route", got, err)
		}
	}
}

func testInvite(t *testing.T) string {
	t.Helper()
	if os.Getenv("DVN_RELAY_TEST") != "1" || os.Getenv("DVN_P2P_TEST") != "1" {
		t.Skip("requires a private test server and STUN opt-in")
	}
	return os.Getenv("DVN_INVITE")
}

func TestRouteAgreement(t *testing.T) {
	endpoint := testInvite(t)
	for _, tc := range []struct {
		name        string
		host, guest bool
		want        string
	}{
		{"both-direct", true, true, "direct"}, {"host-only", true, false, "mixed"}, {"guest-only", false, true, "mixed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, c := context.WithTimeout(context.Background(), 35*time.Second)
			defer c()
			a, err := connectRoom(ctx, roomOptions{invite: endpoint, build: defaultBuild, p2p: tc.host})
			if err != nil {
				t.Fatal(err)
			}
			defer a.close()
			b, err := connectRoom(ctx, roomOptions{invite: endpoint, build: defaultBuild, p2p: tc.guest, code: await(t, a, "room").Room})
			if err != nil {
				t.Fatal(err)
			}
			defer b.close()
			start := time.Now()
			for _, l := range []*peerLink{a, b} {
				chosen := await(t, l, "connected").Route
				direct := chosen == "local" || chosen == "p2p4" || chosen == "p2p6"
				t.Log("selected", chosen, "after", time.Since(start).Round(time.Millisecond))
				if tc.want == "direct" && !direct || tc.want != "direct" && chosen != tc.want {
					t.Fatal("incorrect route")
				}
				if !direct && !(*serverProfile)(nil).validDescription(l.pc.LocalDescription().SDP, false) {
					t.Fatal("mixed room leaked a direct candidate")
				}
			}
			checkBothChannels(t, a, b)
		})
	}
}

func checkBothChannels(t *testing.T, a, b *peerLink) {
	t.Helper()
	for _, label := range []string{controlLabel, datagramLabel} {
		value := []byte("transport check")
		start := time.Now()
		if a.writePeer(label, value) != nil || !bytes.Equal(await(t, b, label).Data, value) || b.writePeer(label, value) != nil || !bytes.Equal(await(t, a, label).Data, value) {
			t.Fatal("round trip mismatch")
		}
		t.Log(label, "RTT", time.Since(start).Round(time.Microsecond))
	}
}

// Model a second network on which no direct addresses are usable. Its
// endpoint opts in but provides only actual TURN allocations. The normal
// host must still connect in the same room without user intervention.
func TestUnavailableDirectPath(t *testing.T) {
	endpoint := testInvite(t)
	ctx, c := context.WithTimeout(context.Background(), 35*time.Second)
	defer c()
	a, err := connectRoom(ctx, roomOptions{invite: endpoint, build: defaultBuild, p2p: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	b, err := dialRoom(ctx, roomOptions{invite: endpoint, build: defaultBuild, p2p: true, code: await(t, a, "room").Room})
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	for {
		_, raw, e := b.conn.Read(ctx)
		if e != nil {
			t.Fatal("signal timeout")
		}
		var m Signal
		if json.Unmarshal(raw, &m) != nil {
			t.Fatal("bad envelope")
		}
		if m.T == "peer" {
			b.servers = m.Ice
			continue
		}
		if m.T != "signal" {
			continue
		}
		var d webrtc.SessionDescription
		if json.Unmarshal(m.Value, &d) != nil || d.Type != webrtc.SDPTypeOffer {
			t.Fatal("invalid offer")
		}
		if d.SDP == requestDirect {
			if b.announce() != nil || b.setup(b.servers) != nil {
				t.Fatal("setup")
			}
			continue
		}
		if !(*serverProfile)(nil).validDescription(d.SDP, true) || b.pc.SetRemoteDescription(d) != nil || b.localDescription(false) != nil {
			t.Fatal("unable to produce relay-only answer")
		}
		break
	}
	if got := await(t, a, "connected").Route; got != "fallback" {
		t.Fatal("missing TURN fallback", got)
	}
	if got := await(t, b, "connected").Route; got != "relay" {
		t.Fatal("expected relay", got)
	}
	checkBothChannels(t, a, b)
}
