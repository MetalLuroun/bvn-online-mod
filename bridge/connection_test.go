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
	r := message{T: "phase", Step: "rules", HP: 2, Seconds: -1, Qi: 100, Flags: 0x1ffff}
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
