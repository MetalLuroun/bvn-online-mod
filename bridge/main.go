package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
)

// The production endpoint is supplied by the local environment, not checked in.
// The helper has no local HTTP server. Only its parent AIR process speaks here.
var invite = os.Getenv("DVN_INVITE")
var buildID = defaultBuild
var testMode = "off"

func main() { serveUI(os.Stdin, os.Stdout, invite, buildID, testMode == "pair") }

func serveUI(rd io.Reader, wr io.Writer, url, build string, sameHost bool) {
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
	send(message{T: "hello", Text: build})
	var end context.CancelFunc
	var input chan message
	var done chan error
	leaving := false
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
		case m := <-commands:
			switch m.T {
			case "create", "join":
				if end != nil {
					send(message{T: "error", Text: "请先离开当前房间"})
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
				go func(in chan message, finish chan error) {
					finish <- runRoom(room, roomOptions{invite: url, build: build, code: code, sameHost: sameHost}, in, send)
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
			case "phase", "tick", "played":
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
