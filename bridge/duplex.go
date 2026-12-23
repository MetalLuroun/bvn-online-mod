package main

import (
	"encoding/binary"
	"time"
)

// The first native tick anchors the round. Every subsequent frame is
// advanced only when both local and remote buttons for that frame exist.
// No speculation and no echo round trip. No system clock is transmitted.
const (
	packetInput  byte = 7
	turnBits          = 20
	turnMask          = 1<<turnBits - 1
	horizon           = 48
	maxInputLead      = 14
	inputHistory      = 4
	inputHeader       = 11 // type, room generation, round/frame, sampling phase
)

type inputClock struct {
	generation, turn      uint32
	local, paired, played uint32
	keys, pressed         uint32
	buffer                uint32
	home, away, have      [horizon]uint32
	origin                time.Time
	wake                  <-chan time.Time
	active, host          bool
	phase                 phaseTracker
}

// Each endpoint measures the earliest arrival relative to the common
// sampling schedule over a half-second. The guest centers the two delays
// gradually. Delayed packets never renumber inputs or change simulation dt.
type phaseTracker struct {
	latest, samples uint32
	best, report    int
	adjust          time.Duration
}

const phaseUnknown = -32768

func (p *phaseTracker) observe(seq uint32, elapsed time.Duration, other int, host bool) {
	if seq <= p.latest {
		return
	}
	p.latest = seq
	ms := int(elapsed.Milliseconds())
	if ms < -400 || ms > 400 {
		return
	}
	if p.samples == 0 || ms < p.best {
		p.best = ms
	}
	p.samples++
	if p.samples < 15 {
		return
	}
	p.report, p.samples = p.best, 0
	if host || other < -400 || other > 400 {
		return
	}
	// With unequal one-way delays use the midpoint, damping each update.
	shift := (p.best - other) / 3
	if shift > 10 {
		shift = 10
	}
	if shift < -10 {
		shift = -10
	}
	p.adjust = time.Duration(shift) * time.Millisecond
}

func (c *inputClock) start(generation, seq uint32, now time.Time, lag int64, host bool) error {
	if generation == 0 || seq&turnMask != 1 || seq>>turnBits == 0 ||
		(c.generation == generation && c.turn >= seq>>turnBits) {
		return errFrame
	}
	if lag < 0 || host {
		lag = 0
	}
	if lag > 360 {
		lag = 360
	}
	*c = inputClock{generation: generation, turn: seq >> turnBits, local: seq, paired: seq, played: seq,
		origin: now.Add(-time.Duration(lag) * time.Millisecond / 2), active: true, host: host, buffer: c.buffer,
		phase: phaseTracker{report: phaseUnknown}}
	return nil
}

func (c *inputClock) sample(m message) error {
	if m.Pads > 1023 || m.Seq>>turnBits == 0 || m.Buffer > 3 {
		return errFrame
	}
	if c.turn == m.Seq>>turnBits && c.active {
		if m.Seq > c.paired {
			return errFrame
		}
		if m.Seq > c.played {
			c.played = m.Seq
		}
		// Preserve even a press and release between sampling instants.

		c.pressed |= m.Pads &^ c.keys
		c.keys = m.Pads
		c.buffer = m.Buffer
		c.schedule()
	}
	return nil
}

func (c *inputClock) samplingTime(seq uint32) time.Time {
	return c.origin.Add(time.Duration((seq&turnMask)-1) * time.Second / 30)
}
func (c *inputClock) schedule() {
	// Stop advancing if the application is suspended or a peer is missing.
	if !c.active || c.wake != nil || c.local-c.played >= maxInputLead {
		return
	}
	delta := c.phase.adjust
	if delta > time.Millisecond {
		delta = time.Millisecond
	}
	if delta < -time.Millisecond {
		delta = -time.Millisecond
	}
	c.phase.adjust -= delta
	c.origin = c.origin.Add(delta)
	c.wake = time.After(c.nextWait(time.Now()))
}

// Preserve the shared origin across short CPU or network hitches. Resetting
// just one sampling clock would turn a transient spike into seconds of
// extra input delay. Bound recovery to about twice the game rate.
func (c *inputClock) nextWait(now time.Time) time.Duration {
	wait := c.samplingTime(c.local + 1).Sub(now)
	if wait < -time.Second {
		// Do not replay seconds of stale input after a suspended computer.
		c.origin = c.origin.Add(-wait)
		return 0
	}
	if wait < -time.Second/30 {
		return time.Second / 60
	}
	if wait < 0 {
		return 0
	}
	return wait
}
func (c *inputClock) next() ([]byte, error) {
	c.wake = nil
	if !c.active || c.local-c.played >= maxInputLead || c.local&turnMask == turnMask {
		return nil, errFrame
	}
	c.local++
	v := c.keys | c.pressed
	c.pressed = 0
	c.home[c.local%horizon] = v

	return c.packet(), nil
}

// Three fast datagrams and one ordered checkpoint cover four inputs. Every
// packet includes up to three prior samples. The first successor to a lost
// datagram repairs it, and the reliable checkpoint covers a longer burst.
func (c *inputClock) packet() []byte {
	n := c.local&turnMask - 1
	if n > inputHistory {
		n = inputHistory
	}
	b := make([]byte, inputHeader+2*n)
	b[0] = packetInput
	binary.BigEndian.PutUint32(b[1:], c.generation)
	binary.BigEndian.PutUint32(b[5:], c.local)
	binary.BigEndian.PutUint16(b[9:], uint16(c.phase.report))
	for i := uint32(0); i < n; i++ {
		binary.BigEndian.PutUint16(b[inputHeader+2*i:], uint16(c.home[(c.local-i)%horizon]))
	}
	return b
}
func (c *inputClock) channel() string {
	if (c.local&turnMask-1)%inputHistory == 0 {
		return controlLabel
	}
	return datagramLabel
}
func (c *inputClock) ingest(b []byte) error {
	if len(b) < inputHeader+2 || b[0] != packetInput {
		return errFrame
	}
	seq := binary.BigEndian.Uint32(b[5:])
	if !c.active || binary.BigEndian.Uint32(b[1:]) != c.generation || seq>>turnBits != c.turn {
		return nil
	}
	n := seq & turnMask
	if n <= 1 || seq > c.paired+horizon-1 {
		return errFrame
	}
	n--
	if n > inputHistory {
		n = inputHistory
	}
	if len(b) != int(inputHeader+2*n) {
		return errFrame
	}
	other := int(int16(binary.BigEndian.Uint16(b[9:])))
	c.phase.observe(seq, time.Since(c.samplingTime(seq)), other, c.host)
	for i := uint32(0); i < n; i++ {
		frame := seq - i
		v := uint32(binary.BigEndian.Uint16(b[inputHeader+2*i:]))
		if v > 1023 {
			return errFrame
		}
		j := frame % horizon
		if c.have[j] == frame {
			if c.away[j] != v {
				return errFrame
			}
			continue
		}
		if frame <= c.paired {
			continue
		}

		c.have[j], c.away[j] = frame, v
	}
	return nil
}
func (c *inputClock) deliver(send notify) {
	// Optional local playout floor. Network wait counts toward this floor.
	// Sampling and transmission always run at the original rate.
	for c.active && c.local-c.paired > c.buffer && c.have[(c.paired+1)%horizon] == c.paired+1 {
		c.paired++
		i := c.paired % horizon
		a, b := c.home[i], c.away[i]
		if !c.host {
			a, b = b, a
		}

		send(message{T: "pair", Seq: c.paired, Pads: a<<10 | b})
	}
	c.schedule()
}
