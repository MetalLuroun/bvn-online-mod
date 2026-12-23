package main

import "testing"

func TestOnlyGameControlsCanCross(t *testing.T) {
	for _, v := range []message{{T: "dial", TCP: 22}, {T: "phase", Step: "quit"}, {T: "pick"}, {T: "join"}, {T: "create"}, {T: "error"}} {
		if _, accepted := selection(v, true); accepted {
			t.Fatalf("unexpected command %s", v.T)
		}
	}
	clean, valid := selection(message{T: "phase", Step: "client", TCP: 8021, Text: "not sent"}, false)
	if !valid || clean.TCP != 0 || clean.Text != "" {
		t.Fatal("peer command mismatch")
	}
}

func TestBattleRuleDirectionAndBounds(t *testing.T) {
	r := message{T: "phase", Step: "rules", HP: 2, Zoom: 60, Seconds: -1, Qi: 100, Flags: 0x1ffff}
	if got, ok := selection(r, true); !ok || got != r {
		t.Fatal("native rules did not round trip")
	}
	if _, ok := selection(r, false); ok {
		t.Fatal("guest changed battle rules")
	}
	for _, f := range []func(*message){
		func(x *message) { x.HP = 0 }, func(x *message) { x.HP = 101 }, func(x *message) { x.Qi = -1 },
		func(x *message) { x.Seconds = -5 }, func(x *message) { x.Flags++ },
	} {
		bad := r
		f(&bad)
		if _, ok := selection(bad, true); ok {
			t.Fatalf("bad rules accepted: %+v", bad)
		}
	}
	for z := 0; z <= 110; z++ {
		q := r
		q.Zoom = z
		got, valid := selection(q, true)
		want := z >= 50 && z <= 100 && z%10 == 0
		if valid != want || valid && got.Zoom != z {
			t.Fatal("incorrect CAMERA ZOOM RATE preset", z)
		}
	}
	for _, step := range []string{"client", "entered", "rulesReady"} {
		if _, ok := selection(message{T: "phase", Step: step}, true); ok {
			t.Fatal("host spoofed guest")
		}
	}
	for _, step := range []string{"server", "start"} {
		if _, ok := selection(message{T: "phase", Step: step}, false); ok {
			t.Fatal("guest spoofed host")
		}
	}
}

func TestLiveSeatMessages(t *testing.T) {
	for _, lead := range []bool{true, false} {
		v := message{T: "phase", Step: "cursor", Seq: 1<<16 | 1, Picks: 75<<16 | 20, TCP: 80, Text: "forbidden", Pads: 32}
		clean, ok := selection(v, lead)
		if !ok || clean != (message{T: "phase", Step: "cursor", Seq: v.Seq, Picks: v.Picks}) {
			t.Fatal("cursor preview must not send controls")
		}
		for _, bad := range []message{
			{T: "phase", Step: "cursor", Seq: 1, Picks: 75<<16 | 20},
			{T: "phase", Step: "cursor", Seq: 1<<16 | 3},
			{T: "phase", Step: "cursor", Seq: 1<<16 | 2, Picks: 4096 << 16},
			{T: "phase", Step: "cursor", Seq: 1<<16 | 2, Picks: 1024},
			{T: "phase", Step: "pad", Seq: 0},
			{T: "phase", Step: "pad", Seq: 4096},
			{T: "phase", Step: "pad", Seq: 1, Pads: 1024},
		} {
			if _, ok := selection(bad, lead); ok {
				t.Fatal("invalid live message accepted", bad)
			}
		}
		for mask := uint32(0); mask < 1024; mask++ {
			control := message{T: "phase", Step: "pad", Seq: 1, Pads: mask}
			got, ok := selection(control, lead)
			if ok || got != (message{}) {
				t.Fatal("wrong sender or mask", lead, mask)
			}
		}
	}
}
