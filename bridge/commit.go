package main

import (
	"encoding/binary"
	"time"
)

// Two absolute X values, in 1/40 px. Only present when the fighters are
// within 112 px. No extra datagram or round trip. Zero means absent.
func validContact(p uint32) bool {
	a, b := int(p>>16), int(p&65535)
	return p != 0 && a <= 1638*40 && b <= 1638*40 && a-b <= 112*40+1 && b-a <= 112*40+1
}

// Confirm the two masks that the stock host actually consumed. The original
// UDP stream can publish a speculative keyframe while waiting for the peer,
// then publish a different value at the very same index. Use the ordered
// channel for the small definitive pair. No stage, fighter or artwork here.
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
	if m.Contact == 0 {
		return packet[:12], nil
	}
	if !validContact(m.Contact) {
		return nil, errFrame
	}
	binary.BigEndian.PutUint32(packet[12:], m.Contact)
	return packet[:], nil
}

func decodeTick(generation uint32, packet []byte) (message, error) {
	if (len(packet) != 12 && len(packet) != 16) || packet[0] != packetTick {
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
