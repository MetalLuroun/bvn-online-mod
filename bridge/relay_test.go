package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// A mismatched client should get a useful error without consuming the seat.
func TestPrivateRoomRejectsOtherBuild(t *testing.T) {
	if os.Getenv("DVN_RELAY_TEST") != "1" {
		t.Skip("live invitation required")
	}
	secret := os.Getenv("DVN_INVITE")
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	host, err := openLink(ctx, string(secret), defaultBuild, "")
	if err != nil {
		t.Fatal(err)
	}
	defer host.close()
	code := await(t, host, "room").Room
	older, err := openLink(ctx, string(secret), "000000000001", code)
	if err != nil {
		t.Fatal(err)
	}
	defer older.close()
	select {
	case <-older.ctx.Done():
		if !strings.Contains(context.Cause(older.ctx).Error(), "版本不同") {
			t.Fatal("no build mismatch notification")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("version mismatch did not fail promptly")
	}
	same, err := openLink(ctx, string(secret), defaultBuild, code)
	if err != nil {
		t.Fatal(err)
	}
	defer same.close()
	await(t, same, "connected")
	await(t, host, "connected")
	t.Log("older client rejected; seat still available to correct version")
}

func TestOnlyExpectedRelay(t *testing.T) {
	t.Setenv("DVN_RELAY_IPS", "192.0.2.10")
	valid := "a=candidate:321 1 udp 21 192.0.2.10 49161 typ relay raddr 0.0.0.0 rport 0\r\n"
	if !(*serverProfile)(nil).validDescription(testSDP(valid), false) {
		t.Fatal("TURN candidate rejected")
	}
	for _, v := range []string{"", valid + "a=candidate:1 1 udp 50 192.0.2.20 80 typ host\n", "a=candidate:1 1 udp 2 192.0.2.20 52 typ relay"} {
		if (*serverProfile)(nil).validDescription(testSDP(v), false) {
			t.Fatal("non-relay candidate accepted")
		}
	}
}
func testRelay(t *testing.T) (context.Context, *peerLink, *peerLink) {
	t.Helper()
	if os.Getenv("DVN_RELAY_TEST") != "1" {
		t.Skip("live invitation required")
	}
	data := os.Getenv("DVN_INVITE")
	ctx, c := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(c)
	a, e := openLink(ctx, string(data), defaultBuild, "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(a.close)
	code := await(t, a, "room").Room
	b, e := openLink(ctx, string(data), defaultBuild, code)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(b.close)
	await(t, a, "connected")
	await(t, b, "connected")
	return ctx, a, b
}
func await(t *testing.T, l *peerLink, kind string) linkEvent {
	t.Helper()
	for {
		select {
		case <-l.ctx.Done():
			t.Fatal(context.Cause(l.ctx))
		case e := <-l.events:
			if e.Kind == kind {
				return e
			}
		case <-time.After(30 * time.Second):
			t.Fatal("timeout", kind)
		}
	}
}
func TestRealRelay(t *testing.T) {
	_, a, b := testRelay(t)
	for _, l := range []*peerLink{a, b} {
		pair, err := l.pc.SCTP().Transport().ICETransport().GetSelectedCandidatePair()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("TURN selected %s -> %s via %s", pair.Local.Typ, pair.Remote.Typ, pair.Local.Protocol)
	}
	for _, label := range []string{controlLabel, datagramLabel} {
		data := []byte("local input test")
		start := time.Now()
		if e := a.writePeer(label, data); e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(await(t, b, label).Data, data) {
			t.Fatal("mismatch")
		}
		if e := b.writePeer(label, data); e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(await(t, a, label).Data, data) {
			t.Fatal("mismatch")
		}
		t.Log(label, "RTT", time.Since(start))
	}
}
