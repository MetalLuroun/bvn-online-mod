package main

import (
	"encoding/binary"
	"testing"
	"time"
)

func newClocks(t *testing.T) (*inputClock, *inputClock) {
	t.Helper()
	var a, b inputClock
	const first = uint32(1<<turnBits + 1)
	if a.start(7, first, time.Now(), 0, true) != nil || b.start(7, first, time.Now(), 30, false) != nil {
		t.Fatal("clock startup")
	}
	return &a, &b
}
func TestDuplexInputs(t *testing.T) {
	// Exercise every mask, sequence wrap in the history ring, repeated and
	// out-of-order packets and bursts where only the ordered stream survives.
	for _, mode := range []string{"normal", "reverse", "reliable_only", "missing_first", "missing_last"} {
		t.Run(mode, func(t *testing.T) {
			a, b := newClocks(t)
			base := a.local
			for batch := uint32(0); batch < 256; batch++ {
				var fromA, fromB [][]byte
				for i := uint32(0); i < 4; i++ {
					v := batch*4 + i
					if a.sample(message{Seq: a.paired, Pads: v}) != nil || b.sample(message{Seq: b.paired, Pads: 1023 - v}) != nil {
						t.Fatal("local sample")
					}
					x, err := a.next()
					if err != nil {
						t.Fatal(err)
					}
					y, err := b.next()
					if err != nil {
						t.Fatal(err)
					}
					if (i == 3) != (a.channel() == controlLabel) {
						t.Fatal("missing repair packet")
					}
					fromA = append(fromA, x)
					fromB = append(fromB, y)
				}
				order := map[string][]int{"normal": {0, 1, 2, 3}, "reverse": {3, 1, 2, 0, 3}, "reliable_only": {3}, "missing_first": {1, 2, 3}, "missing_last": {0, 1, 3}}[mode]
				na, nb := uint32(0), uint32(0)
				check := func(n *uint32) notify {
					return func(m message) {
						v := batch*4 + *n
						if m.Seq != base+v+1 || m.Pads != v<<10|(1023-v) || m.T != "pair" {
							t.Fatalf("wrong frame at %d: %+v", v, m)
						}
						*n++
					}
				}
				for _, i := range order {
					if err := a.ingest(fromB[i]); err != nil {
						t.Fatal(err)
					}
					if err := b.ingest(fromA[i]); err != nil {
						t.Fatal(err)
					}
					a.deliver(check(&na))
					b.deliver(check(&nb))
				}
				if na != 4 || nb != 4 {
					t.Fatalf("missing pairs: %d %d", na, nb)
				}
			}
		})
	}
}
func TestDuplexNeverInventsInputs(t *testing.T) {
	a, b := newClocks(t)
	first := a.paired
	// The same local binding may go down and up between game ticks.
	for _, mask := range []uint32{544, 0} {
		if a.sample(message{Seq: first, Pads: mask}) != nil {
			t.Fatal("tap")
		}
	}
	x, _ := a.next()
	y, _ := b.next()
	a.deliver(func(message) { t.Fatal("advanced without P2") })
	if err := a.ingest(y); err != nil {
		t.Fatal(err)
	}
	if err := b.ingest(x); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*inputClock{a, b} {
		c.deliver(func(m message) {
			if m.Pads != 544<<10 {
				t.Fatal("tap lost or belongs to wrong player")
			}
		})
		if c.paired != first+1 {
			t.Fatal("wrong frame")
		}
	}
	next, _ := a.next()
	if binary.BigEndian.Uint16(next[inputHeader:]) != 0 {
		t.Fatal("stuck tap")
	}
	if err := b.ingest(next); err != nil {
		t.Fatal(err)
	}
	b.deliver(func(message) { t.Fatal("peer drove the local clock") })
	if b.paired != first+1 {
		t.Fatal("unconfirmed frame")
	}
}
func TestDuplexBounds(t *testing.T) {
	a, b := newClocks(t)
	first := a.paired
	x, _ := a.next()
	if err := b.ingest(x); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func([]byte){
		func(b []byte) { b[0] = packetTCP }, func(b []byte) { b[inputHeader] = 4 },
		func(b []byte) { b[inputHeader+1] = 1 },
		func(b []byte) { binary.BigEndian.PutUint32(b[5:], first+100) },
		func(b []byte) { binary.BigEndian.PutUint32(b[5:], first) },
	} {
		p := append([]byte{}, x...)
		bad(p)
		if b.ingest(p) == nil {
			t.Fatal("invalid or conflicting frame accepted")
		}
	}
	for i := 0; i < len(x); i++ {
		if b.ingest(x[:i]) == nil {
			t.Fatal("truncation accepted")
		}
	}
	if b.sample(message{Seq: first, Pads: 1024}) == nil || b.sample(message{Seq: first + 2}) == nil {
		t.Fatal("invalid button set or ACK")
	}
	if err := b.start(8, first, time.Now(), 1, false); err != nil {
		t.Fatal(err)
	}
	if b.ingest(x) != nil || b.have[(first+1)%horizon] != 0 {
		t.Fatal("old room leaked")
	}
	for i := 0; i < maxInputLead; i++ {
		if _, err := b.next(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.next(); err == nil {
		t.Fatal("unbounded advance")
	}
}

func TestHitchPreservesSamplingPhase(t *testing.T) {
	a, _ := newClocks(t)
	origin := a.origin
	now := origin.Add(320 * time.Millisecond)
	for n := 0; n < 24; n++ {
		wait := a.nextWait(now)
		if a.origin != origin || wait < 0 {
			t.Fatal("local sampling phase jumped")
		}
		if n < 12 && wait != time.Second/60 {
			t.Fatal("unbounded catch-up", n, wait)
		}
		now = now.Add(wait)
		a.local++
	}
	if now.Sub(a.samplingTime(a.local)) > time.Millisecond {
		t.Fatal("never caught up")
	}
	if a.start(a.generation, a.played, time.Now(), 0, true) == nil {
		t.Fatal("duplicate round")
	}
	if a.nextWait(now.Add(3*time.Second)) != 0 || a.origin == origin {
		t.Fatal("application resume loop")
	}
}

func TestSamplingPhaseAdjustment(t *testing.T) {
	var p phaseTracker
	for i := uint32(1); i <= 15; i++ {
		p.observe(i, 22*time.Millisecond, 52, false)
	}
	if p.adjust != -10*time.Millisecond || p.report != 22 {
		t.Fatal(p)
	}
	for i := uint32(16); i <= 30; i++ {
		p.observe(i, 52*time.Millisecond, 22, false)
	}
	if p.adjust != 10*time.Millisecond {
		t.Fatal("phase did not reverse")
	}
	// An impossible or uninitialized report cannot reposition our clock.
	for i := uint32(31); i <= 45; i++ {
		p.observe(i, 10*time.Millisecond, phaseUnknown, false)
	}
	if p.adjust != 10*time.Millisecond {
		t.Fatal("invalid report")
	}
}

// Changing local jitter protection must never delay signals to the other
// player, predict a missing mask, reorder frames or alter a committed mask.
func TestPlayoutFloor(t *testing.T) {
	a, b := newClocks(t)
	if a.sample(message{Seq: a.paired, Buffer: 4}) == nil {
		t.Fatal("unbounded buffer")
	}
	first := a.local
	count := uint32(0)
	receive := func(m message) {
		count++
		if m.T != "pair" || m.Seq != first+count || m.Pads != count<<10|2*count {
			t.Fatalf("bad pair %#v", m)
		}
	}
	for n := uint32(1); n <= 7; n++ {
		if a.sample(message{Seq: a.paired, Pads: n, Buffer: 3}) != nil || b.sample(message{Seq: b.paired, Pads: 2 * n}) != nil {
			t.Fatal("sampling")
		}
		x, e1 := a.next()
		y, e2 := b.next()
		if e1 != nil || e2 != nil || a.ingest(y) != nil || b.ingest(x) != nil {
			t.Fatal("packet")
		}
		a.deliver(receive)
		b.deliver(func(message) {})
		if a.paired != first+max(n, 3)-3 || b.paired != first+n {
			t.Fatalf("unexpected local or remote delay, slot %d", n)
		}
	}
	if a.sample(message{Seq: a.paired, Buffer: 0}) != nil {
		t.Fatal("clear buffer")
	}
	a.deliver(receive)
	if a.paired != first+7 {
		t.Fatal("did not flush all already confirmed frames")
	}
	if _, err := a.next(); err != nil {
		t.Fatal(err)
	}
	a.deliver(receive)
	if a.paired != first+7 {
		t.Fatal("delivered unconfirmed frame")
	}
}
