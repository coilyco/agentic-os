package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// drop and close reach a linked host's seat for the operator and the director only
// (COI-4917). The caller's daemon says who asks. See references/mesh.md.
const (
	meshClose = "mesh_close"
	meshDrop  = "mesh_drop"
	meshStash = "mesh_stash"
	// remoteEndFeature is how a client knows the daemon relays drop and close.
	remoteEndFeature = "remote-end"
)

// meshEndWait covers the unpushed check and a harness's clean exit.
var meshEndWait = time.Minute

// splitHost takes `name@host` apart. A trailing ref stays on the name.
func splitHost(target string) (rest, host string) {
	if _, ref := splitRef(target); ref != "" {
		return target, ""
	}
	at := strings.LastIndex(target, "@")
	if at <= 0 || at == len(target)-1 {
		return target, ""
	}
	return target[:at], target[at+1:]
}

// relayEnd hands a close or drop naming another host to that host's daemon. It reports
// false for a target on this host, leaving message.Target bare.
func (d *daemon) relayEnd(cl *client, message *frame, relay string) (bool, error) {
	rest, host := splitHost(message.Target)
	if host == "" {
		return false, nil
	}
	if d.isSelfHost(host) {
		message.Target = rest
		return false, nil
	}
	caller := d.byToken(message.Token)
	if caller != nil && !clearRoles[caller.role] {
		return true, withExit(exitUsage, fmt.Errorf("the %s role may not reach a session on another host, only the operator and the director do", caller.role))
	}
	if caller == nil {
		if err := d.typingRefusal(cl, "a process inside a session must present its session token to reach another host"); err != nil {
			return true, err
		}
	}
	link := d.linkTo(host)
	if link == nil {
		return true, d.noLink(host)
	}
	name, ref := splitRef(rest)
	request := frame{Type: relay, Force: message.Force, Operator: caller == nil}
	if caller != nil {
		request.Role, request.Identity = caller.role, caller.identity
		if ref == "" {
			ref = d.seenRef(caller, name+"@"+link.host)
		}
		if ref == "" {
			return true, withExit(exitUsage, fmt.Errorf("%s@%s was not in a listing you took, and names are reused. "+
				"Run `treehouse agents` first, or use %s@<ref>@%s", name, link.host, name, link.host))
		}
	}
	request.Target = name
	if ref != "" {
		request.Target += "@" + ref
	}
	id, kind := message.ID, "closed"
	switch relay {
	case meshDrop:
		kind = "dropped"
	case meshStash:
		kind = "draft_stashed"
	}
	go func() {
		defer d.guard("mesh end")
		reply, err := link.call(request, meshEndWait)
		if err == nil && !safeWord(reply.Session) {
			err = fmt.Errorf("%s answered without a session", link.host)
		}
		if err != nil {
			_ = cl.c.write(frame{Type: "error", ID: id, Error: caretControls(clip(err.Error())), Code: exitCodeFor(err), Reason: reply.Reason})
			return
		}
		_ = cl.c.write(frame{Type: kind, ID: id, Session: reply.Session + "@" + link.host, Code: reply.Code,
			Text: caretControls(oneLine(reply.Text, maxBlockedNotice))})
	}()
	return true, nil
}

func (d *daemon) seenRef(caller *ptySession, name string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.seen[caller.name][name]
}

// noteSeenRemote adds a linked host's seats to what a seat has listed.
func (d *daemon) noteSeenRemote(caller *ptySession, seats []meshSeat) {
	if caller == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.seen[caller.name] == nil {
		d.seen[caller.name] = map[string]string{}
	}
	for _, seat := range seats {
		d.seen[caller.name][seat.To] = seat.Ref
	}
}

// meshEnd closes or drops a session here for a peer. The role is the peer daemon's word,
// taken over an authenticated link, and it is checked again on this side.
func (d *daemon) meshEnd(link *meshLink, message frame) frame {
	refuse := func(err error) frame {
		return frame{Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)}
	}
	by := "the operator on " + link.host
	if !message.Operator {
		if !clearRoles[message.Role] || !safeIdentity(message.Identity) {
			return refuse(withExit(exitUsage, errors.New("only the operator and the director may reach a session on another host")))
		}
		by = message.Role + " " + message.Identity + "@" + link.host
	}
	name, ref := splitRef(strings.TrimSpace(message.Target))
	if name == "" || strings.Contains(name, "@") || (!message.Operator && ref == "") {
		return refuse(withExit(exitUsage, errors.New("a close, drop or stash over the mesh names a session on this host and its ref, and is not relayed on")))
	}
	s, err := d.oneTarget(name)
	if err != nil {
		return refuse(err)
	}
	if ref != "" && ref != sessionRef(s.name, s.started) {
		return refuse(withExit(exitUsage, fmt.Errorf("%s is a different session now than the one you listed. Run `treehouse agents`", s.name)))
	}
	if message.Type == meshDrop {
		return frame{Session: s.name, Text: d.dropPending(s, by, message.Operator)}
	}
	if message.Type == meshStash {
		// The role passed the director check above, and only the summary goes back.
		_, text, err := d.stashFor(s, nil, "", by)
		if err != nil {
			return refuse(err)
		}
		return frame{Session: s.name, Text: text}
	}
	code, err := d.endSession(s, message.Force, by)
	if err != nil {
		return refuse(err)
	}
	return frame{Session: s.name, Code: code}
}
