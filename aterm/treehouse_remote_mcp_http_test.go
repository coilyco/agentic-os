package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"
)

// brokerFront stands in for the broker's /v1/mcp: it relays each request as mcp-http and
// plays the answer back, reading no MCP and keeping no stream state.
type brokerFront struct {
	r    *brokeredRig
	ws   *websocket.Conn
	mu   sync.Mutex
	next int
	wait map[string]chan brokerMsg
}

func newBrokerFront(r *brokeredRig, ws *websocket.Conn) *brokerFront {
	f := &brokerFront{r: r, ws: ws, wait: map[string]chan brokerMsg{}}
	go func() {
		for {
			select {
			case <-r.ctx.Done():
				return
			case m := <-r.b.mcpHTTP:
				f.mu.Lock()
				ch := f.wait[m.Call]
				f.mu.Unlock()
				if ch != nil {
					ch <- m
				}
			}
		}
	}()
	return f
}

func (f *brokerFront) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	f.mu.Lock()
	f.next++
	id := fmt.Sprintf("h%d", f.next)
	ch := make(chan brokerMsg, 256)
	f.wait[id] = ch
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.wait, id)
		f.mu.Unlock()
	}()
	headers := map[string]string{}
	for _, name := range mcpHTTPForwarded {
		if v := req.Header.Get(name); v != "" {
			headers[name] = v
		}
	}
	token, _ := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	call := brokerMsg{Type: "treehouse.reg.mcp-http.v1", Call: id, Token: token, Method: req.Method, Headers: headers, Data: string(body)}
	if err := f.r.b.write(f.ws, call); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	flusher := w.(http.Flusher)
	for {
		select {
		case m := <-ch:
			switch m.Type {
			case "treehouse.reg.mcp-http-head.v1":
				for name, value := range m.Headers {
					w.Header().Set(name, value)
				}
				w.WriteHeader(m.Status)
				flusher.Flush()
			case "treehouse.reg.mcp-http-data.v1":
				_, _ = io.WriteString(w, m.Data)
				flusher.Flush()
			case "treehouse.reg.mcp-http-end.v1":
				return
			}
		case <-req.Context().Done():
			_ = f.r.b.write(f.ws, brokerMsg{Type: "treehouse.reg.mcp-http-cancel.v1", Call: id})
			return
		}
	}
}

// The carrier answers a relayed request that would hurt the daemon with a status and no
// handler call: a method the stream does not use, and a body past the cap.
func TestTheCarrierRefusesARelayedRequestItWillNotRun(t *testing.T) {
	r, ws := remoteRig(t, "scratch-seat")
	front := newBrokerFront(r, ws)
	for name, call := range map[string]brokerMsg{
		"a method not served": {Method: http.MethodPut},
		"a body too large":    {Method: http.MethodPost, Data: strings.Repeat("x", mcpHTTPBody+1)},
	} {
		ch := make(chan brokerMsg, 8)
		front.mu.Lock()
		front.wait["refused"] = ch
		front.mu.Unlock()
		call.Type, call.Call, call.Token = "treehouse.reg.mcp-http.v1", "refused", r.mcpToken(t, nil)
		if err := r.b.write(ws, call); err != nil {
			t.Fatal(err)
		}
		head := awaitOn(t, ch, name+" head")
		if head.Type != "treehouse.reg.mcp-http-head.v1" || head.Status < 400 {
			t.Fatalf("%s: %+v", name, head)
		}
		for m := awaitOn(t, ch, name+" end"); m.Type != "treehouse.reg.mcp-http-end.v1"; m = awaitOn(t, ch, name+" end") {
		}
	}
}
