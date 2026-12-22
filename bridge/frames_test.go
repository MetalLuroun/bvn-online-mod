package main

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestInputHistory(t *testing.T) {
	cases := []struct {
		name                     string
		path                     []int
		delivered                []byte
		recovered, missing, late int
	}{
		{"no loss", []int{1, 2, 3, 4, 5}, []byte{1, 2, 3, 4, 5}, 0, 0, 0},
		{"two missing", []int{1, 4, 5}, []byte{1, 2, 3, 4, 5}, 2, 0, 0},
		{"late and repeated", []int{3, 3, 1, 2, 5, 4}, []byte{1, 2, 3, 4, 5}, 3, 0, 4},
		{"long outage", []int{1, 6, 3, 7}, []byte{1, 4, 5, 6, 7}, 2, 2, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var w frameWriter
			var r frameReader
			var packets [][]byte
			var got []byte
			send := func(b []byte) error { got = append(got, b[3]); return nil }
			source := []byte{2, 8, 0, 0, 0, 33}
			for i := 1; i <= 7; i++ {
				source[3] = byte(i)
				packets = append(packets, w.encode(7, source))
			}
			if err := r.accept(8, packets[5], send); err != nil || len(got) > 0 {
				t.Fatal("wrong match")
			}
			for _, i := range tc.path {
				if e := r.accept(7, packets[i-1], send); e != nil {
					t.Fatal(e)
				}
			}
			if !bytes.Equal(got, tc.delivered) || int(r.recovered) != tc.recovered || int(r.missing) != tc.missing || int(r.late) != tc.late {
				t.Fatal(got, r)
			}
		})
	}
}

func TestRandomLossAndOrdering(t *testing.T) {
	random := rand.New(rand.NewSource(4231))
	var tx frameWriter
	var rx frameReader
	var total uint32
	var delayed []byte
	apply := func(b []byte) error {
		total++
		if len(b) != 8 || b[0] != 2 || b[1] != 9 || b[2] != byte(total>>8) || b[3] != byte(total) {
			t.Fatalf("expected %d, received %v", total, b)
		}
		return nil
	}
	for i := uint32(1); i <= 10000; i++ {
		pkt := tx.encode(6, []byte{2, 9, byte(i >> 8), byte(i), 1, 0, 0, 0})
		if random.Intn(100) < 18 && i-rx.last < 3 && i != 10000 {
			if random.Intn(2) == 0 {
				delayed = pkt
			}
			continue
		}
		if e := rx.accept(6, pkt, apply); e != nil {
			t.Fatal(e)
		}
		if delayed != nil {
			if e := rx.accept(6, delayed, apply); e != nil {
				t.Fatal(e)
			}
			delayed = nil
		}
	}
	t.Logf("%d delivered in order, %d recovered, %d late copies suppressed, %d missing", total, rx.recovered, rx.late, rx.missing)
	if total != 10000 || rx.missing != 0 || rx.recovered < 1000 {
		t.Fatal(total, rx)
	}
}
func TestFrameLength(t *testing.T) {
	var w frameWriter
	var r frameReader
	if w.encode(1, nil) != nil || w.encode(1, make([]byte, maxPayload+1)) != nil {
		t.Fatal("size limit")
	}
	for _, n := range []int{1, 29, 31, maxPayload, 15, 20, 50, 13, 4, 7} {
		b := bytes.Repeat([]byte{byte(n)}, n)
		count := 0
		err := r.accept(1, w.encode(1, b), func(p []byte) error {
			count++
			if !bytes.Equal(p, b) {
				t.Fatal("length changed")
			}
			return nil
		})
		if err != nil || count != 1 {
			t.Fatal(err, count)
		}
	}
	for _, m := range [][]byte{nil, {0}, {0, 0, 0, 1, 0, 0, 0, 1, 2, 2, 0}, {0, 0, 0, 1, 0, 0, 0, 6, 3, 0, 1, 2, 3, 4}} {
		if e := r.accept(1, m, func([]byte) error { t.Fatal("invalid data delivered"); return nil }); e == nil {
			t.Fatal("accepted invalid data")
		}
	}
}

func TestStaleStateWithoutDroppingInputs(t *testing.T) {
	var guard snapshotGuard
	update := func(frame uint16) []byte { return []byte{2, 9, byte(frame >> 8), byte(frame), 0, 0, 0, 0} }
	syncFrame := func(frame uint16) []byte {
		b := make([]byte, 22)
		b[0], b[1], b[2], b[3], b[4] = 2, 10, byte(frame>>8), byte(frame), 1
		return b
	}
	tests := []struct {
		packet   []byte
		wantDrop bool
	}{
		{syncFrame(1), false}, {update(276), false}, {syncFrame(279), false},
		{update(279), false}, {syncFrame(279), false}, {update(330), false},
		{update(330), false}, {syncFrame(279), true}, {update(369), false},
		{syncFrame(372), false}, {syncFrame(30)[:21], false}, {nil, false},
		{[]byte{2, 8, 0, 2, 0, 12}, false}, {update(65534), false}, {syncFrame(1), false},
		{update(1), false}, {syncFrame(65534), true}, {update(2000), false},
		{update(0), false}, {syncFrame(93), false},
	}
	for i, tt := range tests {
		before := bytes.Clone(tt.packet)
		if got := guard.obsolete(tt.packet); got != tt.wantDrop || !bytes.Equal(before, tt.packet) {
			t.Fatalf("case %d: drop=%v, mutated=%v", i, got, !bytes.Equal(before, tt.packet))
		}
	}
}
