package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"time"
)

// This is also the (newline delimited JSON) loopback interface of the launcher.
// Remote peers can exchange game selections and a small set of transitions,
// but cannot send arbitrary local commands or control the adapter addresses.
type message struct {
	P2P          bool         `json:"p2p,omitempty"`
	Route        string       `json:"route,omitempty"`
	Probe        *probeReport `json:"probe,omitempty"`
	Variation    int64        `json:"variation,omitempty"`
	T            string       `json:"t"`
	Code         string       `json:"code,omitempty"`
	Text         string       `json:"text,omitempty"`
	Step         string       `json:"step,omitempty"`
	TCP          int          `json:"tcp,omitempty"`
	UDP          int          `json:"udp,omitempty"`
	Ms           int64        `json:"ms,omitempty"`
	Sent         uint64       `json:"sent,omitempty"`
	Received     uint64       `json:"received,omitempty"`
	FramePackets uint32       `json:"packets,omitempty"`
	Recovered    uint64       `json:"recovered,omitempty"`
	Late         uint64       `json:"late,omitempty"`
	Missing      uint64       `json:"missing,omitempty"`
	Filtered     uint64       `json:"filtered,omitempty"`
	HP           float64      `json:"hp,omitempty"`
	Seconds      int          `json:"seconds,omitempty"`
	Qi           float64      `json:"qi,omitempty"`
	Zoom         int          `json:"zoom,omitempty"`
	Flags        uint32       `json:"flags,omitempty"`
	Face         uint32       `json:"face,omitempty"`
	Picks        uint32       `json:"picks,omitempty"`
	Seq          uint32       `json:"seq,omitempty"`
	Pads         uint32       `json:"pads,omitempty"`
	Buffer       uint32       `json:"buffer,omitempty"` // local keys command only
	Pixels       uint8        `json:"pixels,omitempty"`
	Contact      uint32       `json:"contact,omitempty"`
}
type notify func(message)

func selection(m message, host bool) (message, bool) {
	if m.T != "phase" {
		return message{}, false
	}
	v := message{T: m.T, Step: m.Step}
	switch m.Step {
	case "server", "start":
		return v, host
	case "client", "entered", "rulesReady":
		return v, !host
	case "return", "back":
		return v, true
	case "cursor":
		// Preview only. High 16 bits are the local match number, low bits
		// are fighter (1) or assist (2). Never transmit a choice or a seat.
		v.Seq, v.Picks, v.Face = m.Seq, m.Picks, m.Face
		stage := v.Seq & 65535
		return v, v.Seq>>16 > 0 && (stage == 1 || stage == 2) && v.Picks>>16 <= 4095 && v.Picks&65535 <= 1023
	case "loaded":
		v.Picks = m.Picks
		return v, v.Picks != 0
	case "rules":
		// Only the host may specify the small subset of native battle
		// settings. No opaque save objects or string values cross the link.
		// These are the presets in the desktop LIFE, TIME, CAMERA ZOOM RATE and ORIGINAL QI menus.
		if host && (m.HP == .5 || m.HP == 1 || m.HP == 2 || m.HP == 3 || m.HP == 5) &&
			(m.Seconds == -1 || m.Seconds == 30 || m.Seconds == 60 || m.Seconds == 90) &&
			(m.Qi == 0 || m.Qi == 100 || m.Qi == 200 || m.Qi == 300) && m.Flags < 1<<17 &&
			m.Zoom >= 50 && m.Zoom <= 100 && m.Zoom%10 == 0 {
			v.HP, v.Seconds, v.Qi, v.Flags, v.Zoom = m.HP, m.Seconds, m.Qi, m.Flags, m.Zoom
			return v, true
		}
	}
	return message{}, false
}
func sendSignal(l *peerLink, m message) error {
	clean, ok := selection(m, l.lead)
	if !ok {
		return errors.New("联机指令无效")
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return errLink
	}
	return l.writePeer(controlLabel, append([]byte{packetControl}, b...))
}

type roomOptions struct {
	profile             *serverProfile
	invite, build, code string
	sameHost, p2p       bool
}

func runRoom(ctx context.Context, opts roomOptions, in <-chan message, send notify) error {
	l, err := connectRoom(ctx, opts)
	if err != nil {
		return err
	}
	defer l.close()
	game := newTunnel(l, 1)
	defer func() { game.stop() }()
	var serverReady, guestReady, connected bool
	var returning, localClosed, remoteClosed bool
	var returnDeadline time.Time
	var inputs inputClock
	beginReturn := func() {
		returning = true
		inputs = inputClock{}
		returnDeadline = time.Now().Add(16 * time.Second)
	}
	resetGame := func() {
		if game.udp != nil || serverReady || guestReady {
			game.stop()
			game = newTunnel(l, game.round+1)
		}
		serverReady = false
		guestReady = false
	}
	lastPing := time.Now()
	rtt, prev, variation := int64(-1), int64(-1), int64(-1)
	ping := time.NewTicker(2 * time.Second)
	defer ping.Stop()
	pendingPings := make(map[uint64]time.Time)
	var received int
	var control controlQueue
	var reset = time.Now()
	for {
		select {
		case <-l.ctx.Done():
			return context.Cause(l.ctx)
		case <-ctx.Done():
			return ctx.Err()
		case <-control.deadline:
			if control.flush(control.waiting, game.recvTCP) != nil {
				game.disconnected()
			}
		case <-game.gameClosed:
			if returning {
				continue
			}
			beginReturn()
			m := message{T: "phase", Step: "return"}
			if err := sendSignal(l, m); err != nil {
				return err
			}
			send(m)
		case <-ping.C:
			if returning && time.Now().After(returnDeadline) {
				return errors.New("返回房间超时，请重新建房")
			}
			if !connected {
				continue
			}
			if time.Since(lastPing) > 16*time.Second {
				return errLink
			}
			b := make([]byte, 9)
			b[0] = packetPing
			now := time.Now()
			for key, then := range pendingPings {
				if now.Sub(then) > 16*time.Second {
					delete(pendingPings, key)
				}
			}
			id := uint64(now.UnixMilli())
			pendingPings[id] = now
			binary.BigEndian.PutUint64(b[1:], id)
			if e := l.writePeer(controlLabel, b); e != nil {
				return e
			}

		case <-inputs.wake:
			payload, err := inputs.next()
			if err != nil {
				return err
			}
			if err = l.writePeer(inputs.channel(), payload); err != nil {
				return err
			}
			inputs.deliver(send)
		case cmd, ok := <-in:
			if !ok || cmd.T == "leave" {
				return nil
			}
			if !connected {
				continue
			}
			if returning && cmd.Step != "back" {
				continue
			}
			if cmd.T == "keys" {
				before := inputs.buffer
				if err := inputs.sample(cmd); err != nil {
					return err
				}
				if inputs.buffer < before {
					inputs.deliver(send)
				}
				continue
			}
			if cmd.T == "halt" {
				if cmd.Seq == inputs.turn && inputs.active {
					if inputs.local&turnMask > 1 && inputs.channel() != controlLabel {
						if err := l.writePeer(controlLabel, inputs.packet()); err != nil {
							return err
						}
					}
					inputs.active = false
					inputs.wake = nil
				}
				continue
			}
			if cmd.T == "played" {
				if !l.lead && control.flush(cmd.Seq, game.recvTCP) != nil {
					game.disconnected()
				}
				continue
			}
			if cmd.T == "tick" {
				if !l.lead || game.udp == nil {
					return errLink
				}
				if cmd.Seq&turnMask == 1 {
					if err := inputs.start(game.round, cmd.Seq, time.Now(), 0, true); err != nil {
						return err
					}
					inputs.schedule()
				}
				packet, err := encodeTick(game.round, cmd)
				if err != nil {
					return err
				}
				if err = l.writePeer(controlLabel, packet); err != nil {
					return err
				}
				continue
			}
			if cmd.T == "phase" && cmd.Step == "server" && l.lead {
				serverReady = true
			}
			if cmd.T == "phase" && cmd.Step == "return" {
				beginReturn()
			}
			if cmd.T == "phase" && cmd.Step == "back" {
				if !returning || localClosed {
					continue
				}
				// AIR has explicitly left the battle. Closing the local stream
				// before this point would present a spurious disconnect dialog.
				localClosed = true
				control = controlQueue{}
				resetGame()
			}
			if err := sendSignal(l, cmd); err != nil {
				return err
			}
		case ev := <-l.events:
			switch ev.Kind {
			case "room", "negotiating":
				send(message{T: ev.Kind, Code: ev.Room, Route: ev.Route})
			case "connected":
				connected = true
				lastPing = time.Now()
				send(message{T: "online", Route: ev.Route})
			case datagramLabel:
				if returning {
					continue
				}
				if len(ev.Data) > 0 && ev.Data[0] == packetInput {
					if game.udp == nil {
						continue
					}
					if err := inputs.ingest(ev.Data); err != nil {
						return err
					}
					inputs.deliver(send)
					continue
				}
				if len(ev.Data) <= 4 || game.udp == nil || binary.BigEndian.Uint32(ev.Data) != game.round {
					continue
				}
				if err := game.incoming.accept(game.round, ev.Data, func(data []byte) error {
					if !l.lead && len(data) == 22 && data[0] == 2 && data[1] == 10 {
						observePacket("rx", game.round, data)
						// Only paired game-frame state can be applied by the guest.
						return nil
					}
					return game.recvUDP(data)
				}); err != nil {
					return err
				}
			case controlLabel:
				if time.Since(reset) > time.Second {
					reset = time.Now()
					received = 0
				}
				received++
				if received > 180 {
					return errLink
				}
				b := ev.Data
				if len(b) < 1 {
					return errLink
				}
				switch b[0] {
				case packetInput:
					if returning || game.udp == nil {
						continue
					}
					if err := inputs.ingest(b); err != nil {
						return err
					}
					inputs.deliver(send)
				case packetTick:
					if returning || game.udp == nil {
						continue
					}
					if l.lead {
						return errLink
					}
					m, err := decodeTick(game.round, b)
					if err != nil {
						return err
					}
					if m.Seq != 0 {
						if m.Seq&turnMask == 1 {
							if err = inputs.start(game.round, m.Seq, time.Now(), rtt, false); err != nil {
								return err
							}
							inputs.schedule()
						}
						control.through = m.Seq
						send(m)
					}
				case packetTCP:
					if returning {
						continue
					}
					if len(b) <= 5 || game.udp == nil || binary.BigEndian.Uint32(b[1:]) != game.round {
						continue
					}
					if !l.lead && control.through != 0 {
						if err := control.hold(b[5:], send); err != nil {
							return err
						}
					} else if err := game.recvTCP(b[5:]); err != nil {
						game.disconnected()
					}
				case packetPing:
					if len(b) != 9 {
						return errLink
					}
					b[0] = packetPong
					if e := l.writePeer(controlLabel, b); e != nil {
						return e
					}
				case packetPong:
					if len(b) != 9 {
						return errLink
					}
					id := binary.BigEndian.Uint64(b[1:])
					then, ok := pendingPings[id]
					if !ok {
						continue
					}
					delete(pendingPings, id)
					delta := time.Since(then).Milliseconds()
					if delta >= 0 && delta <= 30000 {
						lastPing = time.Now()
						if prev >= 0 {
							variation = delta - prev
							if variation < 0 {
								variation = -variation
							}
						}
						prev = delta
						if rtt < 0 {
							rtt = delta
						} else {
							rtt = (rtt*2 + delta) / 3
						}
						in := game.incoming
						route, err := l.selectedRoute()
						if err != nil {
							return err
						}
						send(message{T: "stats", Route: route, Variation: variation, Ms: rtt, Sent: l.sent.Load(), Received: l.received.Load(), Filtered: game.filtered.Load(),
							FramePackets: in.last, Recovered: in.recovered, Late: in.late, Missing: in.missing})
					}
				case packetServerOnline:
					if returning {
						continue
					}
					if l.lead || len(b) != 5 {
						return errLink
					}
					game.round = binary.BigEndian.Uint32(b[1:])
					tcp, udp, e := game.startClient(opts.sameHost)
					if e != nil {
						return e
					}
					send(message{T: "dial", TCP: tcp, UDP: udp})
				case packetControl:
					var m message
					if len(b) > 256 || json.Unmarshal(b[1:], &m) != nil {
						return errLink
					}
					validated, valid := selection(m, !l.lead)
					if !valid {
						return errLink
					}
					if returning && validated.Step != "back" {
						continue
					}
					if validated.T == "phase" && validated.Step == "client" && l.lead {
						guestReady = true
					}
					if validated.T == "phase" && validated.Step == "return" {
						beginReturn()
					}
					if validated.Step == "back" {
						if returning {
							remoteClosed = true
						}
					} else {
						send(validated)
					}
				default:
					return errLink
				}
			}
		}
		if returning && localClosed && remoteClosed {
			returning = false
			localClosed = false
			remoteClosed = false
			send(message{T: "detached"})
		}
		if !returning && l.lead && serverReady && guestReady && game.udp == nil {
			if err := game.startServer(ctx, opts.sameHost); err != nil {
				return err
			}
		}
	}
}
