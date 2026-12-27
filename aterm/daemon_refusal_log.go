package main

import "strings"

// channelKind names how a peer reached the daemon, never an address or a device.
func (p peerStanding) channelKind() string {
	var kind []string
	if p.brokered {
		kind = append(kind, "brokered")
	}
	if p.remote {
		kind = append(kind, "remote")
	}
	if p.web {
		kind = append(kind, "web")
	}
	if len(kind) == 0 {
		return "local"
	}
	return strings.Join(kind, "+")
}

// logRefusal writes one line per connection, frame type and reason, so a locked device
// that keeps asking cannot fill the journal. No error text, which can echo a request.
func (d *daemon) logRefusal(cl *client, message frame, reason string) {
	if reason == "" {
		return
	}
	key := message.Type + "\x00" + reason
	if cl.refused == nil {
		cl.refused = map[string]bool{}
	}
	if cl.refused[key] {
		return
	}
	cl.refused[key] = true
	d.logf("refused %s: reason=%s channel=%s", clip(message.Type), reason, cl.channelKind())
}
