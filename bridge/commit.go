package main

import (
	"encoding/binary"
	"encoding/hex"
	"time"
)

// Two absolute X values, in 1/40 px. Only present when the fighters are
// within 112 px. No extra datagram or round trip. Zero means absent.
func validContact(p uint32) bool {
	a, b := int(p>>16), int(p&65535)
	return p != 0 && a <= 1638*40 && b <= 1638*40 && a-b <= 112*40+1 && b-a <= 112*40+1
}

// Periodic state has the native 21-byte SYNC layout, indexed by the
// actual game step. The LAN collector runs on a separate wall clock.
func validState(seq uint32, data []byte) bool {
	return len(data) == 21 && data[0] == 10 && (seq&turnMask)%12 == 0 &&
		binary.BigEndian.Uint16(data[1:3]) == uint16(seq) && data[3] > 0
}

// The application checks the pair that the host actually consumed. These
// confirmations do not gate normal play. They also fence native results.
func encodeTick(generation uint32, m message) ([]byte, error) {
	if m.Seq>>20 == 0 || m.Seq&0xfffff == 0 || m.Pads > 0xfffff || m.Pixels > 15 {
		return nil, errFrame
	}
	var packet [16]byte
	packet[0] = packetTick
	binary.BigEndian.PutUint32(packet[1:5], generation)
	binary.BigEndian.PutUint32(packet[5:9], m.Seq)
	// Four otherwise spare bits tell the guest how the four integer
	// coordinates in a native correction round to the nearest pixel.
	packet[9] = byte(m.Pads>>16) | m.Pixels<<4
	binary.BigEndian.PutUint16(packet[10:12], uint16(m.Pads))
	out := packet[:12]
	if m.Contact != 0 {
		if !validContact(m.Contact) {
			return nil, errFrame
		}
		binary.BigEndian.PutUint32(packet[12:], m.Contact)
		out = packet[:]
	}
	if m.Text != "" {
		if len(m.Text) != 42 {
			return nil, errFrame
		}
		data, err := hex.DecodeString(m.Text)
		if err != nil || !validState(m.Seq, data) {
			return nil, errFrame
		}
		out = append(out, data...)
	}
	return out, nil
}

func decodeTick(generation uint32, packet []byte) (message, error) {
	n := len(packet)
	if (n != 12 && n != 16 && n != 33 && n != 37) || packet[0] != packetTick {
		return message{}, errFrame
	}
	if binary.BigEndian.Uint32(packet[1:5]) != generation {
		return message{}, nil
	}
	seq := binary.BigEndian.Uint32(packet[5:9])
	if seq>>20 == 0 || seq&0xfffff == 0 {
		return message{}, errFrame
	}
	pads := uint32(packet[9]&15)<<16 | uint32(binary.BigEndian.Uint16(packet[10:]))
	m := message{T: "tick", Seq: seq, Pads: pads, Pixels: packet[9] >> 4}
	if n > 16 {
		state := packet[n-21:]
		if !validState(seq, state) {
			return message{}, errFrame
		}
		m.Text = hex.EncodeToString(state)
		packet = packet[:n-21]
	}
	if len(packet) == 16 {
		m.Contact = binary.BigEndian.Uint32(packet[12:])
		if !validContact(m.Contact) {
			return message{}, errFrame
		}
	}
	return m, nil
}

// The stock round-result TCP command can overtake the guest's last visual
// tick. Keep the stream opaque. Release it locally after AIR has consumed
// the preceding inputs, with a bounded compatibility timeout.
type controlQueue struct {
	through, waiting uint32
	queued           []byte
	deadline         <-chan time.Time
}

func (q *controlQueue) hold(data []byte, send notify) error {
	if len(data) == 0 || len(q.queued)+len(data) > 256*1024 {
		return errLink
	}
	q.queued = append(q.queued, data...)
	if q.waiting == 0 {
		q.waiting = q.through
		q.deadline = time.After(600 * time.Millisecond)
		send(message{T: "drain", Seq: q.waiting})
	}
	return nil
}

func (q *controlQueue) flush(id uint32, deliver func([]byte) error) error {
	if id == 0 || id != q.waiting {
		return nil
	}
	if id == q.through {
		q.through = 0
	}
	b := q.queued
	q.queued = nil
	q.deadline = nil
	q.waiting = 0
	return deliver(b)
}
