package main

import (
	"encoding/binary"
	"errors"
)

// The game owns its 30 Hz clock. We never insert a predicted game action.
// On the unordered channel send a small sliding history with each datagram.
// This recovers a short burst without an extra RTT, while late copies cannot
// move the original engine's input cursor backwards. No extra datagrams.
const (
	historyLimit = 32
	frameHeader  = 10 // room generation, datagram number, two history lengths
	maxPayload   = maxDatagram - frameHeader
)

// The supplied engine sometimes transmits the cached state again when
// waiting for input. A real capture contained UPDATE(330), then a second
// SYNC(279). Applying this at the guest rewinds HP and position without
// rewinding the move timeline. Inspect only the two verified wire shapes.
// No filtering of key commands: a repeated UPDATE may release a stalled peer.
type snapshotGuard struct {
	frame uint16
	seen  bool
}

func (g *snapshotGuard) obsolete(b []byte) bool {
	if len(b) == 8 && b[0] == 2 && b[1] == 9 {
		// Read every native update, including frame zero on a new match.
		g.frame = binary.BigEndian.Uint16(b[2:4])
		g.seen = true
		return false
	}
	if len(b) != 22 || b[0] != 2 || b[1] != 10 || !g.seen {
		return false
	}
	// Comparing the signed delta handles the 16-bit frame counter wrap.
	return int16(binary.BigEndian.Uint16(b[2:4])-g.frame) < 0
}

type frameWriter struct {
	index       uint32
	prev, older []byte
}

func (w *frameWriter) encode(round uint32, payload []byte) []byte {
	if len(payload) < 1 || len(payload) > maxPayload {
		return nil
	}
	w.index++
	prev, older := w.prev, w.older
	if len(payload)+len(prev)+len(older) > maxPayload {
		older = nil
	}
	if len(payload)+len(prev) > maxPayload {
		prev = nil
	}
	b := make([]byte, frameHeader, frameHeader+len(payload)+len(prev)+len(older))
	binary.BigEndian.PutUint32(b, round)
	binary.BigEndian.PutUint32(b[4:], w.index)
	b[8] = byte(len(older))
	b[9] = byte(len(prev))
	b = append(b, older...)
	b = append(b, prev...)
	b = append(b, payload...)
	if len(payload) <= historyLimit {
		w.older = w.prev
		w.prev = append([]byte(nil), payload...)
	} else {
		w.older = nil
		w.prev = nil
	}
	return b
}

var errFrame = errors.New("对局数据格式不符，请核对版本")

type frameReader struct {
	last                     uint32
	recovered, late, missing uint64
}

func (r *frameReader) accept(round uint32, b []byte, deliver func([]byte) error) error {
	if len(b) <= frameHeader || len(b) > maxDatagram {
		return errFrame
	}
	if binary.BigEndian.Uint32(b) != round {
		return nil
	}
	n := binary.BigEndian.Uint32(b[4:])
	a, c := int(b[8]), int(b[9])
	if n == 0 || a > historyLimit || c > historyLimit || frameHeader+a+c >= len(b) || a != 0 && (n < 3 || c == 0) || c != 0 && n < 2 {
		return errFrame
	}
	if n <= r.last {
		r.late++
		return nil
	}
	body := b[frameHeader:]
	for i, p := range [...][]byte{body[:a], body[a : a+c], body[a+c:]} {
		if len(p) == 0 {
			continue
		}
		step := n - uint32(2-i)
		if step <= r.last {
			continue
		}
		if err := deliver(p); err != nil {
			return err
		}
		if i < 2 {
			r.recovered++
		}
		if step > r.last+1 {
			r.missing += uint64(step - r.last - 1)
		}
		r.last = step
	}
	return nil
}
