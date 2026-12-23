package main

import "testing"

func TestContactCoordinates(t *testing.T) {
	tick := message{T: "tick", Seq: 3<<20 | 614, Pads: 32, Pixels: 4}
	normal, err := encodeTick(17, tick)
	if err != nil || len(normal) != 12 {
		t.Fatal("changed the non-contact packet")
	}
	for _, contact := range []uint32{400<<16 | 1710, 65520<<16 | 65520, 63246<<16 | 63001, 1<<16 | 4481} {
		tick.Contact = contact
		packet, err := encodeTick(17, tick)
		if err != nil || len(packet) != 16 || string(packet[:12]) != string(normal) {
			t.Fatal("contact modified buttons or tick")
		}
		if got, err := decodeTick(17, packet); err != nil || got != tick {
			t.Fatal("lost contact data", got)
		}
		if got, err := decodeTick(18, packet); err != nil || got.Seq != 0 {
			t.Fatal("crossed session boundary")
		}
	}
	for _, bad := range []uint32{65535<<16 | 65535, 5000, 5000 << 16, 4294967295} {
		tick.Contact = bad
		if _, err := encodeTick(17, tick); err == nil {
			t.Fatal("invalid contact accepted")
		}
		forged := append(append([]byte{}, normal...), byte(bad>>24), byte(bad>>16), byte(bad>>8), byte(bad))
		if _, err := decodeTick(17, forged); err == nil {
			t.Fatal("invalid contact delivered")
		}
	}
}

func TestCommittedMasks(t *testing.T) {
	for _, v := range []message{
		{T: "tick", Seq: 1<<20 | 1},
		{T: "tick", Seq: 42<<20 | 992, Pads: 544<<10 | 128},
		{T: "tick", Seq: 0xffffffff, Pads: 0xfffff, Pixels: 15},
	} {
		packet, err := encodeTick(555, v)
		if err != nil || len(packet) != 12 {
			t.Fatal("invalid confirmation", err)
		}
		got, err := decodeTick(555, packet)
		if err != nil || got != v {
			t.Fatal("confirmation failed to round trip", err, got)
		}
		if got, err = decodeTick(556, packet); err != nil || got.Seq != 0 {
			t.Fatal("old confirmation entered the next room")
		}
		for n := 0; n < len(packet); n++ {
			if _, err = decodeTick(555, packet[:n]); err == nil {
				t.Fatal("accepted truncated tick", n)
			}
		}
	}
	for _, bad := range []message{
		{Seq: 1<<20 | 1, Pads: 1 << 20}, {Seq: 1 << 20}, {Seq: 1}, {Seq: 1<<20 | 1, Pixels: 16},
	} {
		if _, err := encodeTick(555, bad); err == nil {
			t.Fatal("accepted invalid mask or reserved frame")
		}
	}
	valid, _ := encodeTick(2, message{Seq: 1<<20 | 1})
	for i := uint8(0); i < 16; i++ {
		valid[9] = i << 4
		if v, err := decodeTick(2, valid); err != nil || v.Pixels != i || v.Pads != 0 {
			t.Fatal("pixel hints changed buttons")
		}
	}
	valid[9] = 0
	valid[8] = 0
	if _, err := decodeTick(2, valid); err == nil {
		t.Fatal("accepted reserved zero frame")
	}
}

func TestControlWaitsForPlayback(t *testing.T) {
	q := controlQueue{through: 4<<20 | 197}
	var requests []message
	send := func(m message) { requests = append(requests, m) }
	if err := q.hold([]byte("round"), send); err != nil {
		t.Fatal(err)
	}
	if err := q.hold([]byte(" result"), send); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].T != "drain" || requests[0].Seq != q.through || q.deadline == nil {
		t.Fatal("expected one ordered flush request")
	}
	var delivered string
	deliver := func(b []byte) error { delivered += string(b); return nil }
	_ = q.flush(q.through-1, deliver)
	if delivered != "" {
		t.Fatal("unrelated tick released result")
	}
	newest := q.through + 1
	q.through = newest
	if err := q.flush(requests[0].Seq, deliver); err != nil {
		t.Fatal(err)
	}
	if delivered != "round result" || q.through != newest || q.deadline != nil || q.queued != nil {
		t.Fatal("result changed or next frame lost")
	}
	_ = q.flush(requests[0].Seq, deliver)
	if err := q.hold([]byte("2"), send); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[1].Seq != newest {
		t.Fatal("missing follow-up")
	}
	if err := q.hold(make([]byte, 256*1024), send); err == nil {
		t.Fatal("accepted unbounded queue")
	}
	_ = q.flush(newest, deliver)
	if delivered != "round result2" || q.through != 0 {
		t.Fatal("duplicated result")
	}
}

func TestStateMustBelongToItsConfirmedTick(t *testing.T) {
	for _, c := range []uint32{0, 400<<16 | 1710} {
		v := message{T: "tick", Seq: 1<<20 | 12, Pads: 32, Contact: c, Text: "0a000c015a03e8012c027001f403e8012c028001f4"}
		raw, err := encodeTick(1, v)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeTick(1, raw)
		if err != nil || got != v {
			t.Fatal("checkpoint not preserved", got, err)
		}
		raw[len(raw)-19]++
		if _, err = decodeTick(1, raw); err == nil {
			t.Fatal("stale checkpoint accepted")
		}
		v.Seq += 12
		if _, err = encodeTick(1, v); err == nil {
			t.Fatal("wrong tick")
		}
		v.Text = "unexpected data"
		if _, err = encodeTick(1, v); err == nil {
			t.Fatal("arbitrary payload")
		}
	}
}
