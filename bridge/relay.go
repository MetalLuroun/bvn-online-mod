// DVN's original room server handles invitations and short-lived TURN
// credentials. Only the peers understand the native game transport.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

const (
	serverVersion = "dvn-02"
	defaultBuild  = "000000000105"
	controlLabel  = "dvn-room"
	datagramLabel = "dvn-frames"
	maxMessage    = 12288
	maxDatagram   = 1200
)

var (
	invitePattern = regexp.MustCompile("^/[a-f0-9]{36}/$")
	codePattern   = regexp.MustCompile("^[A-HJ-NP-Z2-9]{6}$")
	errLink       = errors.New("联机已断开，请重新建房")
	errPair       = errors.New("中转连接失败，请换个网络或重新建房")
)

func roomHTTPClient(profile *serverProfile) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:     profile.tlsConfig(),
			TLSHandshakeTimeout: 6 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func relayEndpoint(invite string) (string, error) {
	invite = strings.TrimSpace(invite)
	u, err := url.Parse(invite)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Host != u.Hostname() || u.RawQuery != "" || u.Fragment != "" || !invitePattern.MatchString(u.EscapedPath()) {
		return "", errors.New("客户端联机配置不完整")
	}

	u.Scheme = "wss"
	u.Path += "local-socket"
	return u.String(), nil
}

type Signal struct {
	T       string             `json:"t"`
	Msg     string             `json:"msg"`
	Version string             `json:"version"`
	Code    string             `json:"code"`
	Build   string             `json:"build"`
	Seat    int                `json:"seat"`
	Paired  bool               `json:"paired"`
	Relay   bool               `json:"relay"`
	Ice     []webrtc.ICEServer `json:"ice"`
	Value   json.RawMessage    `json:"value"`
}
type linkEvent struct {
	Kind  string
	Room  string
	Route string
	Data  []byte
}
type peerLink struct {
	profile                     *serverProfile
	ctx                         context.Context
	cancel                      context.CancelCauseFunc
	conn                        *websocket.Conn
	pc                          *webrtc.PeerConnection
	events                      chan linkEvent
	lead                        bool
	preferDirect, direct, mixed bool
	servers                     []webrtc.ICEServer
	code                        string
	open                        atomic.Bool
	mu                          sync.RWMutex
	ready                       map[string]bool
	channels                    map[string]*webrtc.DataChannel
	stopOnce                    sync.Once
	sent, received              atomic.Uint64
	txPackets, rxPackets        atomic.Uint64
}

func (l *peerLink) emit(e linkEvent) {
	select {
	case <-l.ctx.Done():
		return
	case l.events <- e:
	default:
		l.cancel(errors.New("网络消息积压，请重新建房"))
	}
}
func (l *peerLink) close() {
	l.stopOnce.Do(func() {
		l.cancel(context.Canceled)
		l.mu.RLock()
		pc := l.pc
		l.mu.RUnlock()
		if pc != nil {
			_ = pc.Close()
		}
		_ = l.conn.CloseNow()
	})
}
func (l *peerLink) write(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return errLink
	}
	ctx, c := context.WithTimeout(l.ctx, 6*time.Second)
	defer c()
	if l.conn.Write(ctx, websocket.MessageText, data) != nil {
		return errLink
	}
	return nil
}
func openLink(parent context.Context, invite, build, code string) (*peerLink, error) {
	return connectRoom(parent, roomOptions{invite: invite, build: build, code: code})
}
func connectRoom(parent context.Context, opts roomOptions) (*peerLink, error) {
	l, err := dialRoom(parent, opts)
	if err != nil {
		return nil, err
	}
	go func() { defer l.close(); l.cancel(l.readSignals()) }()
	return l, nil
}
func dialRoom(parent context.Context, opts roomOptions) (*peerLink, error) {
	build, code := opts.build, opts.code
	endpoint, err := relayEndpoint(opts.invite)
	if err != nil {
		return nil, err
	}
	if code != "" && !codePattern.MatchString(code) {
		return nil, errors.New("请输入六位房间码")
	}
	ctx, c := context.WithTimeout(parent, 9*time.Second)
	defer c()
	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{
		HTTPClient: roomHTTPClient(opts.profile),
		HTTPHeader: http.Header{"Origin": []string{"null"}}, Subprotocols: []string{"dvn-local-v1"},
	})
	if err != nil {
		return nil, errors.New("连不上服务器，请核对 BVN1 连接码、网络和系统时间")
	}
	if conn.Subprotocol() != "dvn-local-v1" {
		conn.CloseNow()
		return nil, errLink
	}
	conn.SetReadLimit(16384)
	life, cancel := context.WithCancelCause(parent)
	l := &peerLink{profile: opts.profile, preferDirect: opts.p2p, ctx: life, cancel: cancel, conn: conn, events: make(chan linkEvent, 300), lead: code == "", code: code, ready: make(map[string]bool), channels: make(map[string]*webrtc.DataChannel)}
	msg := map[string]any{"version": serverVersion, "build": build, "t": "join", "code": code}
	if l.lead {
		// Existing DVN rooms require a valid lobby configuration. Selection and
		// fight rules are set by the original desktop game on its own channels.
		msg["t"] = "create"
		msg["hp"] = 2000
		msg["map"] = "shumatsu_no_tani"
		msg["seconds"] = 0
		msg["startQi"] = 100
		msg["wins"] = 2
		msg["delay"] = 3
	}
	if err = l.write(msg); err != nil {
		l.close()
		return nil, err
	}
	return l, nil
}
func (l *peerLink) readSignals() error {
	for {
		typ, b, e := l.conn.Read(l.ctx)
		if e != nil {
			return errLink
		}
		if typ != websocket.MessageText {
			return errLink
		}
		var m Signal
		if json.Unmarshal(b, &m) != nil {
			return errLink
		}
		switch m.T {
		case "hello":
			if m.Version != serverVersion {
				return errors.New("房间协议已更新，请使用新版客户端")
			}
		case "room":
			if m.Seat != 0 && m.Seat != 1 || (m.Seat == 0) != l.lead || !codePattern.MatchString(m.Code) || l.code != "" && l.code != m.Code {
				return errLink
			}
			l.code = m.Code
			l.emit(linkEvent{Kind: "room", Room: l.code})
		case "error", "closed", "cancelled":
			// Older compatible servers called every mismatch a client update.
			if strings.Contains(m.Msg, "版本不同") {
				return errors.New("版本不同，请核对双方的原版完整版本号和 Mod 版本")
			}
			if m.Msg != "" && len(m.Msg) < 260 {
				return errors.New(m.Msg)
			}
			return errLink
		case "left":
			return errors.New("对方已离开房间")
		case "peer":
			if !m.Relay || len(m.Ice) == 0 || !l.profile.acceptsICE(m.Ice) || len(l.servers) != 0 || l.code == "" {
				return errPair
			}
			l.servers = m.Ice
			l.emit(linkEvent{Kind: "negotiating", Room: l.code, Route: "options"})
			if l.lead {
				if err := l.announce(); err != nil {
					return err
				}
			}
		case "signal":
			if len(l.servers) == 0 {
				return errPair
			}
			var desc webrtc.SessionDescription
			if json.Unmarshal(m.Value, &desc) != nil {
				return errPair
			}
			want := webrtc.SDPTypeOffer
			if l.lead {
				want = webrtc.SDPTypeAnswer
			}
			if desc.Type != want {
				return errPair
			}
			if l.pc == nil {
				if err := l.agree(desc.SDP); err != nil {
					return err
				}
				continue
			}
			if l.pc.RemoteDescription() != nil || !l.profile.validDescription(desc.SDP, l.direct) {
				return errPair
			}
			if err := l.pc.SetRemoteDescription(desc); err != nil {
				return errPair
			}
			if !l.lead {
				if err := l.localDescription(false); err != nil {
					return err
				}
			}
		}
	}
}
func (s *serverProfile) allowedRelay(addr string) bool {
	if s != nil {
		return s.relays[addr]
	}
	if net.ParseIP(addr).To4() == nil {
		return false
	}
	for _, v := range strings.Split(os.Getenv("DVN_RELAY_IPS"), ",") {
		if strings.TrimSpace(v) == addr {
			return true
		}
	}
	return false
}
func (l *peerLink) localDescription(offer bool) error {
	var d webrtc.SessionDescription
	var err error
	if offer {
		d, err = l.pc.CreateOffer(nil)
	} else {
		d, err = l.pc.CreateAnswer(nil)
	}
	if err != nil {
		return errPair
	}
	done := webrtc.GatheringCompletePromise(l.pc)
	if err = l.pc.SetLocalDescription(d); err != nil {
		return errPair
	}
	select {
	case <-l.ctx.Done():
		return errLink
	case <-done:
	case <-time.After(7 * time.Second):
	}
	local := l.pc.LocalDescription()
	if local == nil || !l.profile.validDescription(local.SDP, l.direct) {
		if l.direct {
			return errors.New("未能取得可用的直连或中转地址，请尝试仅中转")
		}
		return errors.New("未取得中转地址，请确认网络可访问 TURN")
	}
	return l.write(map[string]any{"t": "signal", "value": local})
}
func (l *peerLink) setup(servers []webrtc.ICEServer) error {
	var settings webrtc.SettingEngine
	settings.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	settings.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeTCP4})
	settings.SetICETimeouts(6*time.Second, 14*time.Second, 2*time.Second)
	settings.SetRelayAcceptanceMinWait(0)
	policy := webrtc.ICETransportPolicyRelay
	if l.direct {
		servers = directSettings(&settings, servers)
		policy = webrtc.ICETransportPolicyAll
	}
	api := webrtc.NewAPI(webrtc.WithSettingEngine(settings))
	pc, err := api.NewPeerConnection(webrtc.Configuration{ICEServers: servers, ICETransportPolicy: policy})
	if err != nil {
		return errPair
	}
	l.mu.Lock()
	if l.ctx.Err() != nil {
		l.mu.Unlock()
		_ = pc.Close()
		return errLink
	}
	l.pc = pc
	l.mu.Unlock()
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed {
			l.cancel(errPair)
		}
	})
	pc.OnDataChannel(l.acceptChannel)
	if l.lead {
		unordered := false
		zero := uint16(0)
		for _, p := range []struct {
			name string
			opts *webrtc.DataChannelInit
		}{{controlLabel, nil}, {datagramLabel, &webrtc.DataChannelInit{Ordered: &unordered, MaxRetransmits: &zero}}} {
			d, e := pc.CreateDataChannel(p.name, p.opts)
			if e != nil {
				return errPair
			}
			l.acceptChannel(d)
		}
	}
	go func() {
		select {
		case <-l.ctx.Done():
		case <-time.After(25 * time.Second):
			if !l.open.Load() {
				l.cancel(errPair)
			}
		}
	}()
	return nil
}
func (l *peerLink) acceptChannel(dc *webrtc.DataChannel) {
	label := dc.Label()
	if label != controlLabel && label != datagramLabel {
		l.cancel(errPair)
		return
	}
	l.mu.Lock()
	if l.channels[label] != nil {
		l.mu.Unlock()
		l.cancel(errPair)
		return
	}
	l.channels[label] = dc
	l.mu.Unlock()
	dc.OnError(func(error) { l.cancel(errLink) })
	dc.OnClose(func() { l.cancel(errLink) })
	dc.OnOpen(func() {
		l.mu.Lock()
		l.ready[label] = true
		both := l.ready[controlLabel] && l.ready[datagramLabel]
		l.mu.Unlock()
		if both && !l.open.Swap(true) {
			route, e := l.selectedRoute()
			if e != nil {
				l.cancel(errPair)
				return
			}
			l.emit(linkEvent{Kind: "connected", Route: route})
		}
	})
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		if m.IsString || len(m.Data) == 0 || len(m.Data) > maxMessage || label == datagramLabel && len(m.Data) > maxDatagram {
			l.cancel(errLink)
			return
		}
		l.received.Add(uint64(len(m.Data)))
		l.rxPackets.Add(1)
		l.emit(linkEvent{Kind: label, Data: m.Data})
	})
}
func (l *peerLink) writePeer(label string, data []byte) error {
	if len(data) == 0 || len(data) > maxMessage || label == datagramLabel && len(data) > maxDatagram {
		return fmt.Errorf("游戏数据超出单包上限")
	}
	l.mu.RLock()
	dc := l.channels[label]
	l.mu.RUnlock()
	if dc == nil || dc.ReadyState() != webrtc.DataChannelStateOpen {
		return errLink
	}
	if dc.BufferedAmount() > 256*1024 {
		return errors.New("连接拥堵，已停止本场对战")
	}
	if dc.Send(data) != nil {
		return errLink
	}
	l.sent.Add(uint64(len(data)))
	l.txPackets.Add(1)
	return nil
}
