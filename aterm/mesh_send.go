package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// What travels over a mesh link: a send, its receipt and notices, and the roster. The
// receiving daemon writes every stamp, so no sender picks the host in it.

const (
	// The kinds of mesh_event. The words a seat reads are written by its own daemon.
	eventReceipt = "receipt"
	eventIdle    = "idle"
	eventPrompt  = "prompt"
	eventEnded   = "ended"
	eventExpired = "expired"

	maxMeshIdentity = 64
	maxPeerRoles    = 64
	// owedFor is how long a sender's daemon waits for a peer's receipt or notice.
	owedFor      = idleWatchMax + launchWait
	meshListWait = 3 * time.Second
)

// meshSeat is one session on a linked host. To is what send_message takes for it.
type meshSeat struct {
	To       string `json:"to,omitempty"`
	Name     string `json:"name"`
	Host     string `json:"host,omitempty"`
	Role     string `json:"role"`
	Identity string `json:"identity"`
	Seat     string `json:"seat"`
	State    string `json:"state,omitempty"`
	// Ref is what a seat's close or drop over the mesh is checked against.
	Ref string `json:"ref,omitempty"`
	// Activity is the seat's own lane note, so a director on another host reads it.
	Activity string `json:"activity,omitempty"`
	// SameNode says this daemon's machine runs it too. The asking daemon sets it.
	SameNode bool `json:"same_node,omitempty"`
}

// remoteSender is a sender on another host, told over whatever link to it is up then.
type remoteSender struct{ host string }

type owedReceipt struct {
	sender *ptySession
	// remote is a sender on another host, for a message this daemon moved on to a third.
	remote     *remoteSender
	notifyIdle bool
	expires    time.Time
	// from, target and accepted name the message to clients watching for its outcome.
	from, target string
	accepted     time.Time
}

// safeIdentity refuses anything that could close the stamp early or read as a host.
func safeIdentity(value string) bool {
	if value == "" || len(value) > maxMeshIdentity || strings.TrimSpace(value) != value {
		return false
	}
	return !strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) || strings.ContainsRune(`[]@\`, r) })
}

// safeWord is a name or id from a peer that is shown to a seat or used as a key.
func safeWord(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	return !strings.ContainsFunc(value, func(r rune) bool {
		return !(r == '-' || r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r))
	})
}

// meshSeats is this host's seats matching target by resolve's tiers, all for empty.
func (d *daemon) meshSeats(target string) []meshSeat {
	wanted := map[string]bool{}
	if target != "" {
		for _, s := range d.resolve(target) {
			wanted[s.name] = true
		}
	}
	seats := []meshSeat{}
	for _, view := range d.views() {
		if target == "" || wanted[view.Name] {
			seats = append(seats, meshSeat{Name: view.Name, Role: view.Role, Identity: view.Identity, Seat: view.Seat, State: view.State, Ref: view.Ref, Activity: view.Activity})
		}
	}
	return seats
}

// meshPeer is one linked host's answer to a list: its seats and placement weight.
type meshPeer struct {
	host   string
	weight int
	// roles is the only roles the host says it runs, empty for any.
	roles []string
	seats []meshSeat
}

// meshPeers asks every linked host for its seats. One that does not answer is absent.
func (d *daemon) meshPeers() []meshPeer { return d.meshPeersOf(d.mesh.links()) }

func (d *daemon) meshPeersOf(links []*meshLink) []meshPeer {
	found := make([]*meshPeer, len(links))
	var group sync.WaitGroup
	for index, link := range links {
		group.Add(1)
		go func() {
			defer group.Done()
			reply, err := link.call(frame{Type: meshList}, meshListWait)
			if err != nil {
				return
			}
			// A daemon that predates placement sends no weight and counts as 1.
			peer := &meshPeer{host: link.host, weight: 1}
			if reply.Placement != nil {
				peer.weight = min(max(*reply.Placement, 0), maxPlacement)
			}
			for _, role := range reply.SeatRoles {
				if safeRoleSlug(role) && len(peer.roles) < maxPeerRoles {
					peer.roles = append(peer.roles, role)
				}
			}
			for _, seat := range reply.Remote {
				if seat.Ref != "" && !safeWord(seat.Ref) {
					continue
				}
				if !safeWord(seat.Name) || !safeRoleSlug(seat.Role) || !safeIdentity(seat.Identity) || (seat.Seat != "" && !safeWord(seat.Seat)) {
					continue
				}
				seat.Host, seat.To = link.host, seat.Name+"@"+link.host
				seat.SameNode = d.node != "" && link.node == d.node
				if seat.State != "" && !safeWord(seat.State) {
					seat.State = ""
				}
				seat.Activity = cleanLine(seat.Activity, maxActivityRunes)
				peer.seats = append(peer.seats, seat)
			}
			found[index] = peer
		}()
	}
	group.Wait()
	peers := []meshPeer{}
	for _, peer := range found {
		if peer != nil {
			peers = append(peers, *peer)
		}
	}
	return peers
}

// remoteSeats is every seat on every linked host that answers.
func (d *daemon) remoteSeats() []meshSeat {
	var seats []meshSeat
	for _, peer := range d.meshPeers() {
		seats = append(seats, peer.seats...)
	}
	return seats
}

// coordinatorRoles are the roles a send by role alone resolves by rule when several
// seats hold it, the first by name taking the message (COI-5070).
var coordinatorRoles = map[string]bool{"prod-director": true}

// pickCoordinator is the seat a role send goes to by rule, or "" when fewer than two
// hold the role. Remote seats carry name@host in To.
func pickCoordinator(local []string, remote []meshSeat) string {
	type candidate struct{ name, to string }
	var all []candidate
	for _, name := range local {
		all = append(all, candidate{name, name})
	}
	for _, seat := range remote {
		all = append(all, candidate{seat.Name, seat.To})
	}
	if len(all) < 2 {
		return ""
	}
	best := all[0]
	for _, each := range all[1:] {
		if each.name < best.name || (each.name == best.name && each.to < best.to) {
			best = each
		}
	}
	return best.to
}

// coordinatorTarget is where a send to a coordinator role goes, or the target unchanged.
func (d *daemon) coordinatorTarget(target string, sender *ptySession) string {
	role := strings.TrimSpace(target)
	if !coordinatorRoles[role] {
		return target
	}
	var local []string
	for _, s := range d.resolve(role) {
		if s != sender && s.role == role {
			local = append(local, s.name)
		}
	}
	var remote []meshSeat
	for _, seat := range matchRemote(d.remoteSeats(), role) {
		if seat.Role == role {
			remote = append(remote, seat)
		}
	}
	if picked := pickCoordinator(local, remote); picked != "" {
		return picked
	}
	return target
}

// matchRemote applies resolve's tiers across every linked host's seats.
func matchRemote(seats []meshSeat, target string) []meshSeat {
	target = strings.TrimSpace(target)
	for _, match := range []func(meshSeat) bool{
		func(s meshSeat) bool { return s.Name == target },
		func(s meshSeat) bool { return s.Role == target },
		func(s meshSeat) bool { return slugify(s.Identity) == slugify(target) && slugify(target) != "" },
		func(s meshSeat) bool { return s.Seat == target },
	} {
		var found []meshSeat
		for _, seat := range seats {
			if match(seat) {
				found = append(found, seat)
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}

// isSelfHost is whether host names this node, so `name@thishost` stays local. An
// operator alias for this node counts (COI-6009).
func (d *daemon) isSelfHost(host string) bool {
	return d.isThisNode(d.resolveHost(host))
}

// isThisNode is whether host is this node's own name, with no alias read.
func (d *daemon) isThisNode(host string) bool {
	if d.mesh.self == nil {
		return false
	}
	self, err := d.mesh.self()
	host = strings.TrimSuffix(host, ".")
	return err == nil && (strings.EqualFold(host, self) || strings.EqualFold(host, shortName(self)))
}

// linkTo is the link to host, sweeping once for one this daemon can dial itself.
func (d *daemon) linkTo(host string) *meshLink {
	host = d.resolveHost(host)
	if link := d.mesh.link(host); link != nil {
		return link
	}
	d.sweepMesh(func(string, string) {})
	if link := d.mesh.link(host); link != nil {
		return link
	}
	if alias := d.hostAlias(host); alias != "" {
		return d.mesh.link(alias)
	}
	return nil
}

// hostAlias is the tailnet name of the one peer whose machine hostname is host, so
// `seat@kserv` reaches a daemon the tailnet calls something else (COI-5070).
func (d *daemon) hostAlias(host string) string {
	if d.discovery.peers == nil {
		return ""
	}
	_, peers, err := d.discovery.peers()
	if err != nil {
		return ""
	}
	var found []string
	for _, peer := range peers {
		if strings.EqualFold(peer.HostName, host) && !strings.EqualFold(shortName(peer.FQDN), host) {
			found = append(found, shortName(peer.FQDN))
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// noLink is the refusal for a host this daemon holds no link with.
func (d *daemon) noLink(host string) error {
	named := fmt.Sprintf("%q", clip(host))
	if resolved := d.resolveHost(host); !strings.EqualFold(resolved, host) {
		named += fmt.Sprintf(", an alias for %q,", clip(resolved))
	}
	return withExit(exitOffRoster, fmt.Errorf(
		"no mesh link to %s. Linked hosts: %s. A host links once both daemons run the mesh and one of them can dial and trusts the other",
		named, d.mesh.hostNames()))
}

// sendRemote hands a send to the daemon on host and answers the sender with what it
// said. It returns before the answer, as a local send does.
func (d *daemon) sendRemote(c *conn, message frame, sender *ptySession, target, host string) error {
	link := d.linkTo(host)
	if link == nil {
		return d.noLink(host)
	}
	go func() {
		defer d.guard("mesh send")
		if _, err := d.relaySend(c, message, sender, target, link); err != nil {
			_ = c.write(frame{Type: "error", ID: message.ID, Error: err.Error(), Code: exitCodeFor(err)})
		}
	}()
	return nil
}

// relaySend hands one send over link and answers the sender with what the peer said. On
// failure it answers nothing, and refused says the peer itself turned it down.
func (d *daemon) relaySend(c *conn, message frame, sender *ptySession, target string, link *meshLink) (refused bool, err error) {
	id := randomID(6)
	key := link.host + "/" + id
	d.mesh.owe(key, owedReceipt{sender: sender, notifyIdle: message.NotifyIdle, expires: time.Now().Add(owedFor),
		from: sender.role + " " + sender.identity, target: target + "@" + link.host, accepted: time.Now().UTC()})
	limit := meshPace.call
	if message.Wait > 0 {
		limit += min(time.Duration(message.Wait)*time.Second, maxSendWait)
	}
	if message.Effort != "" && !link.has(effortFeature) {
		d.mesh.settle(key)
		return true, withExit(exitUsage, fmt.Errorf("%s runs a treehouse that predates --effort and would open the seat at the role's own level", link.host))
	}
	request := frame{Type: meshSend, SendID: id, Role: sender.role, Identity: sender.identity, Target: target,
		Body: message.Body, Launch: message.Launch, New: message.New, Seat: message.Seat, Effort: message.Effort,
		Wait: message.Wait, NotifyIdle: message.NotifyIdle, Urgent: message.Urgent, Deadline: message.Deadline}
	reply, err := link.call(request, limit)
	if err == nil && reply.Message == nil {
		err = fmt.Errorf("%s answered without a message state", link.host)
	}
	if err != nil {
		d.mesh.settle(key)
		return reply.Error != "", err
	}
	state := peerState(*reply.Message, link.host)
	// A peer that reads the marks echoes them, so silence means it will not alert.
	if (message.Urgent && !reply.Message.Urgent) || (message.Deadline != nil && reply.Message.Deadline == nil) {
		state.Reason = strings.TrimPrefix(state.Reason+". "+link.host+" predates urgent sends and will not alert", ". ")
	}
	state.Urgent, state.Deadline = message.Urgent, message.Deadline
	state.ID, state.From, state.Target = id, sender.role+" "+sender.identity, target+"@"+link.host
	state.Accepted = time.Now().UTC()
	state.SentAt = state.Accepted
	if within := ackWithin(message.Ack); within > 0 {
		d.trackAck(sender, id, target, link.host, "", "", within, func() string { return state.State })
	}
	if finalState(state.State) && (!message.NotifyIdle || state.State == "failed") {
		d.mesh.settle(key)
	}
	_ = c.write(frame{Type: "sent", ID: message.ID, Message: &state})
	shown, cut := bodyHead(message.Body)
	d.broadcastMessage(state, shown, cut)
	return false, nil
}

// peerState is a peer's account of a message, held to known states and safe words.
func peerState(said peerMessage, host string) peerMessage {
	state := peerMessage{State: said.State, Reason: caretControls(clipTo(strings.ReplaceAll(said.Reason, "\n", " "), maxPeerReason))}
	if !slices.Contains([]string{"queued", "held", "launching", "delivered", "failed"}, state.State) {
		state.State, state.Reason = "failed", "the peer named no known state"
	}
	if safeWord(said.Session) {
		state.Session = said.Session + "@" + host
	}
	return state
}

func (m *meshNet) owe(key string, owed owedReceipt) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for earlier, entry := range m.owed {
		if time.Now().After(entry.expires) {
			delete(m.owed, earlier)
		}
	}
	m.owed[key] = owed
}

func (m *meshNet) settle(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.owed, key)
}

func (m *meshNet) owing(key string) (owedReceipt, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	owed, ok := m.owed[key]
	return owed, ok
}

// meshNotice is a receipt or idle notice for a send this daemon made. Only the host it
// was sent to can settle it, since the key holds that host.
func (d *daemon) meshNotice(link *meshLink, message frame) {
	key := link.host + "/" + message.SendID
	owed, ok := d.mesh.owing(key)
	if !ok || message.Message == nil {
		return
	}
	state := peerState(*message.Message, link.host)
	state.ID = message.SendID
	if owed.remote != nil {
		if (message.Kind == eventReceipt && (!owed.notifyIdle || state.State == "failed")) || (message.Kind != eventReceipt && message.Kind != eventPrompt) {
			d.mesh.settle(key)
		}
		if message.Kind == eventReceipt || owed.notifyIdle {
			go d.tellRemote(owed.remote, message.Kind, state)
		}
		return
	}
	where := state.Session
	if where == "" {
		where = "the session on " + link.host
	}
	switch message.Kind {
	case eventReceipt:
		if state.Session == "" {
			state.Target = link.host
		}
		if !owed.notifyIdle || state.State == "failed" {
			d.mesh.settle(key)
		}
		deliverReceipt(owed.sender, state)
		heard := state
		heard.From, heard.Target, heard.Accepted = owed.from, owed.target, owed.accepted
		heard.SentAt = owed.accepted
		d.broadcastMessage(heard, "", false)
	case eventIdle, eventEnded, eventExpired, eventPrompt:
		if !owed.notifyIdle {
			return
		}
		if message.Kind != eventPrompt {
			d.mesh.settle(key)
		}
		tellSender(owed.sender, idleText(message.Kind, where))
	}
}

// tellRemote sends a remote sender one event about its message, if its host is linked.
func (d *daemon) tellRemote(to *remoteSender, kind string, message peerMessage) {
	link := d.mesh.link(to.host)
	if link == nil {
		d.logf("no mesh link to %s, so message %s's %s is lost", to.host, message.ID, kind)
		return
	}
	said := peerMessage{State: message.State, Reason: message.Reason, Session: message.Session}
	if err := link.c.write(frame{Type: meshEvent, Kind: kind, SendID: message.ID, Message: &said}); err != nil {
		d.logf("could not tell %s about message %s: %v", to.host, message.ID, err)
	}
}

// meshDeliver takes a send from the daemon at the other end of link. The role and
// identity are that daemon's word, and the host is this one's own.
func (d *daemon) meshDeliver(link *meshLink, message frame) frame {
	refused := func(code int, format string, args ...any) frame {
		return frame{Error: fmt.Sprintf(format, args...), Code: code}
	}
	if !safeRoleSlug(message.Role) || !safeIdentity(message.Identity) || !safeWord(message.SendID) {
		return refused(exitUsage, "that send names no usable role, identity and id")
	}
	if strings.TrimSpace(message.Body) == "" {
		return refused(exitUsage, "the message is empty")
	}
	if len(message.Body) > maxSendBody {
		return refused(exitUsage, "%v", errSendTooLong())
	}
	target := strings.TrimSpace(message.Target)
	if target == "" || strings.Contains(target, "@") {
		return refused(exitUsage, "a send over the mesh names a session on this host, and is not relayed on")
	}
	if message.Seat != "" && !isNativeHarness(message.Seat) {
		return refused(exitUsage, "no harness named %q", clip(message.Seat))
	}
	if message.Effort != "" {
		if err := checkEffort(message.Seat, message.Effort); err != nil {
			return refused(exitUsage, "%v", err)
		}
		if !message.New && !message.Launch {
			return refused(exitUsage, "an effort rides a send that opens a seat")
		}
	}
	identity := message.Identity + "@" + link.host
	pending := &pendingSend{
		msg: peerMessage{ID: message.SendID, From: message.Role + " " + identity, Target: target, Accepted: time.Now().UTC(),
			Urgent: message.Urgent, Deadline: message.Deadline},
		// The one stamp of a cross-host send, built here from this daemon's name for the peer.
		text:       envelope(message.Role, identity, message.Body),
		replyTo:    identity,
		done:       make(chan struct{}),
		d:          d,
		remote:     &remoteSender{host: link.host},
		notifyIdle: message.NotifyIdle,
	}
	pending.shown, pending.cut = bodyHead(message.Body)

	var targets []*ptySession
	if !message.New {
		targets = d.resolve(target)
	}
	switch {
	case len(targets) > 1:
		names := []string{}
		for _, match := range targets {
			names = append(names, match.name)
		}
		return refused(exitUsage, "%q matches %s, name one", target, strings.Join(names, ", "))
	case len(targets) == 1 && message.Effort != "":
		return refused(exitUsage, "%s is live, so the effort has no seat to open", targets[0].name)
	case len(targets) == 1:
		targets[0].enqueue(pending)
		d.clearAcks(targets[0], link.host, message.Role, message.Identity)
	case (message.New || message.Launch) && safeRoleSlug(target):
		if message.New && d.session(target) != nil {
			return refused(exitUsage, "new opens an instance of a role, and %q is not a role slug", target)
		}
		if err := d.seatRoom(target); err != nil {
			return refused(exitCodeFor(err), "%v", err)
		}
		d.launchFor(pending, target, message.Seat, message.Effort, message.New)
	default:
		return refused(exitOffRoster, "no live session answers to %q. Live: %s", clip(target), d.liveNames())
	}

	limit := 3 * time.Second
	if message.Wait > 0 {
		limit = min(time.Duration(message.Wait)*time.Second, maxSendWait)
	}
	if pending.snapshot().State != "launching" {
		select {
		case <-pending.done:
		case <-time.After(limit):
		}
	}
	snapshot := pending.snapshot()
	if !finalState(snapshot.State) {
		pending.armReceipt()
	}
	return frame{Message: &snapshot}
}

// launchFor holds a send for a seat this daemon opens itself, for a sender with no
// launcher here: one on another host, or the owner.
func (d *daemon) launchFor(pending *pendingSend, role, seat, effort string, fresh bool) {
	pending.target, pending.fresh = role, fresh
	pending.setState("launching", "no live session, one was asked to open")
	d.mu.Lock()
	d.orphans = append(d.orphans, pending)
	d.mu.Unlock()
	d.saveOrphans()
	asker := "the owner"
	if pending.remote != nil {
		asker = pending.remote.host
	}
	d.logf("opening a %s seat for a send from %s", role, asker)
	go func() {
		defer d.guard("mesh launch")
		var err error
		if effort != "" {
			err = d.launchAt(role, seat, effort)
		} else {
			err = d.launch(role, seat)
		}
		if err != nil && d.dropOrphan(pending) {
			d.logf("could not open a %s seat for %s: %v", role, asker, err)
			pending.setState("failed", clipTo(fmt.Sprintf("opening it failed: %v", err), maxReason))
		}
	}()
}

// meshRead answers a peer's status of a seat here, redacting the screen before it leaves
// this host, whatever the asker then does with it.
func (d *daemon) meshRead(message frame) frame {
	target := strings.TrimSpace(message.Target)
	if target == "" || strings.Contains(target, "@") {
		return frame{Error: "a status over the mesh names a session on this host, and is not relayed on", Code: exitUsage}
	}
	s, err := d.oneTarget(target)
	if err != nil {
		return frame{Error: err.Error(), Code: exitCodeFor(err)}
	}
	status := s.statusAs(message.Lines, redactScreen)
	status.Awake = d.awake.state()
	return frame{Session: s.name, Status: &status}
}

// statusRemote asks host's daemon for target's status and answers the client with it.
func (d *daemon) statusRemote(c *conn, message frame, target, host string) {
	defer d.guard("mesh status")
	refuse := func(err error) {
		_ = c.write(frame{Type: "error", ID: message.ID, Error: err.Error(), Code: exitCodeFor(err)})
	}
	link := d.linkTo(host)
	if link == nil {
		refuse(d.noLink(host))
		return
	}
	reply, err := link.call(frame{Type: meshStatus, Target: target, Lines: message.Lines}, meshPace.call)
	if err == nil && (reply.Status == nil || !safeWord(reply.Session)) {
		err = fmt.Errorf("%s answered without a status", link.host)
	}
	if err != nil {
		refuse(err)
		return
	}
	status := statusFromPeer(*reply.Status, reply.Session+"@"+link.host)
	_ = c.write(frame{Type: "status", ID: message.ID, Session: status.Name, Status: &status})
}

// statusFromPeer is a peer's account of a seat, under this daemon's name for it, with no
// control characters for the reader's terminal to act on.
func statusFromPeer(status sessionStatus, name string) sessionStatus {
	status.Name = name
	if !safeWord(status.State) {
		status.State = "unknown"
	}
	if !safeWord(status.TUI) {
		status.TUI = ""
	}
	plain := func(rows []string) []string {
		shown := make([]string, 0, min(len(rows), maxStatusLines))
		for _, row := range rows[max(len(rows)-maxStatusLines, 0):] {
			shown = append(shown, caretControls(row))
		}
		return shown
	}
	status.Screen = plain(status.Screen)
	if status.Prompt != nil {
		status.Prompt = plain(status.Prompt)
	}
	if status.Awake != nil {
		status.Awake.Detail = caretControls(clip(status.Awake.Detail))
	}
	return status
}

// namesSeat is whether target is a seat's own name or its identity, the two ways a bare
// word picks out one seat and not a role or a harness.
func namesSeat(name, identity, target string) bool {
	return name == target || (slugify(identity) == slugify(target) && slugify(target) != "")
}

// refuseSharedName stops a bare name a local seat and a linked host's seat both answer
// to, which reached the local one, delivered (COI-5443). Roles stay local-first.
func (d *daemon) refuseSharedName(message frame) error {
	if message.New || message.Launch {
		return nil
	}
	return d.sharedNameRefusal(message.Target)
}

// oneNamed is oneTarget for a bare name a person typed, refusing one a linked host shares
// (COI-5521). A host or ref in the target already says which seat, so it skips the ask.
func (d *daemon) oneNamed(target string, qualified bool) (*ptySession, error) {
	s, err := d.oneTarget(target)
	if err != nil || qualified {
		return s, err
	}
	if err := d.sharedNameRefusal(target); err != nil {
		return nil, err
	}
	return s, nil
}

// sharedNameRefusal is the refusal for a target a local seat and a linked host both name.
func (d *daemon) sharedNameRefusal(target string) error {
	target = strings.TrimSpace(target)
	if d.mesh.hostNames() == "none" {
		return nil
	}
	local := d.resolve(target)
	if len(local) != 1 || !namesSeat(local[0].name, local[0].identity, target) {
		return nil
	}
	var others []string
	for _, seat := range d.remoteSeats() {
		if namesSeat(seat.Name, seat.Identity, target) {
			others = append(others, seat.To)
		}
	}
	if len(others) == 0 {
		return nil
	}
	here := local[0].name
	if d.mesh.self != nil {
		if self, err := d.mesh.self(); err == nil {
			here += "@" + shortName(self)
		}
	}
	return withExit(exitUsage, fmt.Errorf("%q matches %s and %s, name one", target, here, strings.Join(others, ", ")))
}

var errMeshTargetNotFound = errors.New("no linked host has that session")

// remoteTarget finds the one linked session an unqualified target names.
func (d *daemon) remoteTarget(target string) (name, host string, err error) {
	matches := matchRemote(d.remoteSeats(), target)
	switch len(matches) {
	case 0:
		return "", "", errMeshTargetNotFound
	case 1:
		return matches[0].Name, matches[0].Host, nil
	}
	names := []string{}
	for _, match := range matches {
		names = append(names, match.To)
	}
	return "", "", withExit(exitUsage, fmt.Errorf("%q matches %s, name one", target, strings.Join(names, ", ")))
}
