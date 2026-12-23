package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// Only local profiles or explicit development settings can select a server.
// The helper has no local HTTP server. Only its parent AIR process speaks here.
var invite = os.Getenv("DVN_INVITE")
var buildID = defaultBuild
var testMode = "off"

func main() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	store, _ := os.UserConfigDir()
	profile := loadSettings(filepath.Dir(exe), store, invite, os.Getenv("DVN_RELAY_IPS"), buildID)
	serveUI(os.Stdin, os.Stdout, profile, testMode == "pair")
}

func serveUI(rd io.Reader, wr io.Writer, settings clientSettings, sameHost bool) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	commands := make(chan message, 48)
	var writer sync.Mutex
	enc := json.NewEncoder(wr)
	send := func(m message) {
		writer.Lock()
		defer writer.Unlock()
		if enc.Encode(m) != nil {
			cancel()
		}
	}
	go func() {
		defer cancel()
		scanner := bufio.NewScanner(rd)
		scanner.Buffer(make([]byte, 2048), 4096)
		for scanner.Scan() {
			var m message
			if json.Unmarshal(scanner.Bytes(), &m) != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case commands <- m:
			}
		}
	}()
	send(message{T: "hello", Text: settings.build})
	send(settings.status(""))
	var end context.CancelFunc
	var input chan message
	var done chan error
	leaving := false
	var stopProbe context.CancelFunc
	var result chan message
	stopTest := func() {
		if stopProbe != nil {
			stopProbe()
			stopProbe = nil
			result = nil
		}
	}
	defer stopTest()
	for {
		select {
		case <-ctx.Done():
			if end != nil {
				end()
			}
			return
		case err := <-done:
			end()
			end = nil
			input = nil
			done = nil
			// Cancelling during the initial WebSocket dial can produce
			// a transport error before a room exists. A local leave is
			// acknowledged exactly once, after the ports are released.
			if !leaving && err != nil && !errors.Is(err, context.Canceled) {
				send(message{T: "error", Text: err.Error()})
			} else {
				send(message{T: "left"})
			}
			leaving = false
		case report := <-result:
			stopTest()
			send(report)
		case m := <-commands:
			switch m.T {
			case "configure":
				if end == nil {
					send(settings.configure(m.Text))
				}
			case "cancelProbe":
				stopTest()
			case "probe":
				if end != nil || result != nil {
					continue
				}
				check, c := context.WithCancel(ctx)
				stopProbe = c
				result = make(chan message, 1)
				go func(dst chan message, id uint32) {
					report := diagnose(check)
					dst <- message{T: "probe", Seq: id, Probe: &report}
				}(result, m.Seq)
			case "create", "join":
				stopTest()
				if end != nil {
					send(message{T: "error", Text: "请先离开当前房间"})
					continue
				}
				if settings.server == nil {
					send(message{T: "error", Text: "请先按 V 导入服主发来的服务器连接码"})
					continue
				}
				code := ""
				if m.T == "join" {
					code = m.Code
					if !codePattern.MatchString(code) {
						send(message{T: "error", Text: "房间码应为六位字母或数字"})
						continue
					}
				}
				input = make(chan message, 48)
				done = make(chan error, 1)
				room, c := context.WithCancel(ctx)
				end = c
				opts := roomOptions{invite: settings.server.invite, profile: settings.server, build: settings.build, code: code, sameHost: sameHost, p2p: m.P2P}
				go func(in chan message, finish chan error) {
					finish <- runRoom(room, opts, in, send)
				}(input, done)
			case "leave":
				if end != nil {
					leaving = true
					end()
				} else {
					send(message{T: "left"})
				}
			case "quit":
				return
			case "phase", "tick", "played", "keys", "halt":
				if input != nil {
					select {
					case input <- m:
					default:
						end()
					}
				}
			}
		}
	}
}
