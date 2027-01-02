package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The daemon mesh (COI-4540): one duplex link per pair of host daemons, which either
// end dials and both send requests over. See references/mesh.md.
const (
	meshPath   = "/mesh"
	meshFormat = "treehouse.mesh.v1"
	// meshFeature is how a client knows the daemon routes a `name@host` target.
	meshFeature = "mesh"
	// meshStatusFeature is how a client knows the daemon reads a `name@host` status.
	meshStatusFeature  = "mesh-status"
	daemonMeshEnv      = "ATERM_DAEMON_MESH"
	daemonMeshPeersEnv = "ATERM_DAEMON_MESH_PEERS"

	meshHello   = "mesh_hello"
	meshWelcome = "mesh_welcome"
	meshReply   = "mesh_reply"
	meshSend    = "mesh_send"
	meshList    = "mesh_list"
	meshEvent   = "mesh_event"
	meshStatus  = "mesh_status"
)

// meshPace is how often peers are swept and links pinged. Tests shorten it.
var meshPace = struct{ sweep, ping, pong, call time.Duration }{
	15 * time.Second, 15 * time.Second, 10 * time.Second, 15 * time.Second,
}

// meshLink is a live connection to one peer daemon. host is the peer's tailnet name as
// this daemon established it, never as the peer states it.
type meshLink struct {
	host, fqdn string
	version    string
	// node is the machine the peer says it runs on, empty from a daemon that says none.
	node string
	// kind and features are the peer's own word from its hello or welcome, empty from a
	// daemon that predates them.
	kind     string
	features []string
	// dialed says this daemon opened the link, so TLS authenticated the peer. An
	// accepted one was authenticated by tailscale whois.
	dialed bool
	c      *conn
	ping   func(context.Context) error
	mu     sync.Mutex
	calls  map[string]chan frame
	closed bool
}

func (l *meshLink) call(request frame, limit time.Duration) (frame, error) {
	request.ID = randomID(6)
	answer := make(chan frame, 1)
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return frame{}, fmt.Errorf("the link to %s closed", l.host)
	}
	l.calls[request.ID] = answer
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		delete(l.calls, request.ID)
		l.mu.Unlock()
	}()
	if err := l.c.write(request); err != nil {
		return frame{}, fmt.Errorf("could not send to %s: %w", l.host, err)
	}
	select {
	case reply, ok := <-answer:
		if !ok {
			return frame{}, fmt.Errorf("the link to %s closed before it answered", l.host)
		}
		if reply.Error != "" {
			if reply.Code != 0 {
				return reply, withExit(reply.Code, fmt.Errorf("%s: %s", l.host, reply.Error))
			}
			return reply, fmt.Errorf("%s: %s", l.host, reply.Error)
		}
		return reply, nil
	case <-time.After(limit):
		return frame{}, fmt.Errorf("%s did not answer within %s", l.host, limit)
	}
}

func (l *meshLink) resolveCall(reply frame) {
	l.mu.Lock()
	answer := l.calls[reply.ID]
	delete(l.calls, reply.ID)
	l.mu.Unlock()
	if answer != nil {
		answer <- reply
	}
}

func (l *meshLink) shut() {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.closed = true
	for id, answer := range l.calls {
		close(answer)
		delete(l.calls, id)
	}
	l.mu.Unlock()
	_ = l.c.Close()
}

func (l *meshLink) has(feature string) bool { return slices.Contains(l.features, feature) }

func (l *meshLink) alive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), meshPace.pong)
	defer cancel()
	return l.ping(ctx) == nil
}

// meshNet is every link this daemon holds, and who it may hold one with.
type meshNet struct {
	mu       sync.Mutex
	sweeping sync.Mutex
	off      bool
	// accepted and dialed are keyed by the lowercase short name, one of each at most.
	accepted, dialed map[string]*meshLink
	// owed are sends this daemon made whose receipt has not come back, by host and id.
	owed map[string]owedReceipt

	// trust is who a link is dialed to: nil error means admitted. self is this node's name.
	trust func(tailnetPeerNode) error
	self  func() (string, error)
	// client verifies a dialed peer's certificate. Nil is the system trust store.
	client *http.Client
	// here is onThisHost, a field since a test reaches its "other host" over loopback.
	here func(net.Addr) bool
}

func newMeshNet() *meshNet {
	return &meshNet{here: onThisHost,
		accepted: map[string]*meshLink{}, dialed: map[string]*meshLink{}, owed: map[string]owedReceipt{}}
}

// link is the one a request to host goes over. One this daemon dialed comes first: TLS
// says its other end is that host's daemon, where an accepted one is only its device.
func (m *meshNet) link(host string) *meshLink {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.ToLower(strings.TrimSuffix(host, "."))
	for _, links := range []map[string]*meshLink{m.dialed, m.accepted} {
		if link := links[key]; link != nil {
			return link
		}
		for _, link := range links {
			if strings.EqualFold(link.fqdn, key) {
				return link
			}
		}
	}
	return nil
}

// replyLink is the link a relayed reply goes over: the one the peer dialed when there is
// one, so the peer knows by TLS that this end is this daemon.
func (m *meshNet) replyLink(host string) *meshLink {
	m.mu.Lock()
	accepted := m.accepted[strings.ToLower(host)]
	m.mu.Unlock()
	if accepted != nil {
		return accepted
	}
	return m.link(host)
}

// mayRelayOwner is whether link may carry the owner's words. One this daemon dialed may,
// and an accepted one only from a peer this daemon cannot dial (references/mesh.md).
func (m *meshNet) mayRelayOwner(link *meshLink) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return link.dialed || m.dialed[strings.ToLower(link.host)] == nil
}

// links is one link per peer, sorted by host.
func (m *meshNet) links() []*meshLink {
	m.mu.Lock()
	hosts := []string{}
	for host := range m.dialed {
		hosts = append(hosts, host)
	}
	for host := range m.accepted {
		if m.dialed[host] == nil {
			hosts = append(hosts, host)
		}
	}
	m.mu.Unlock()
	slices.Sort(hosts)
	found := make([]*meshLink, 0, len(hosts))
	for _, host := range hosts {
		if link := m.link(host); link != nil {
			found = append(found, link)
		}
	}
	return found
}

func (m *meshNet) hostNames() string {
	names := []string{}
	for _, link := range m.links() {
		names = append(names, link.host)
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func (m *meshNet) table(link *meshLink) map[string]*meshLink {
	if link.dialed {
		return m.dialed
	}
	return m.accepted
}

// hold files link. A device keeps its first live accepted link, so a second process on
// it cannot take the daemon's place by connecting after it.
func (m *meshNet) hold(link *meshLink) error {
	key := strings.ToLower(link.host)
	m.mu.Lock()
	earlier := m.table(link)[key]
	m.mu.Unlock()
	if earlier != nil && earlier.alive() {
		return fmt.Errorf("%s already holds a mesh link to this daemon", link.host)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if current := m.table(link)[key]; current != nil && current != earlier {
		return fmt.Errorf("%s already holds a mesh link to this daemon", link.host)
	}
	if earlier != nil {
		go earlier.shut()
	}
	m.table(link)[key] = link
	return nil
}

func (m *meshNet) release(link *meshLink) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if key := strings.ToLower(link.host); m.table(link)[key] == link {
		delete(m.table(link), key)
	}
}

func (m *meshNet) dialedTo(fqdn string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dialed[strings.ToLower(shortName(fqdn))] != nil
}

func (m *meshNet) closeAll() {
	m.mu.Lock()
	all := []*meshLink{}
	for _, table := range []map[string]*meshLink{m.accepted, m.dialed} {
		for _, link := range table {
			all = append(all, link)
		}
	}
	m.mu.Unlock()
	for _, link := range all {
		link.shut()
	}
}

// meshTrust is who a link is dialed to: a peer this daemon would let attach, or one the
// operator names by name or tag. A peer's messages reach seats, so it is never all.
func meshTrust(named []string, addresses func() (map[string]string, error), judge func(ip string) error) func(tailnetPeerNode) error {
	return func(peer tailnetPeerNode) error {
		for _, entry := range named {
			entry = strings.TrimSpace(entry)
			if strings.HasPrefix(entry, "tag:") {
				if slices.Contains(peer.Tags, entry) {
					return nil
				}
				continue
			}
			if strings.EqualFold(entry, peer.FQDN) || strings.EqualFold(entry, shortName(peer.FQDN)) {
				return nil
			}
		}
		book, err := addresses()
		if err != nil {
			return err
		}
		ip, ok := book[strings.ToLower(peer.FQDN)]
		if !ok {
			return errors.New("tailscale names no address for that peer")
		}
		return judge(ip)
	}
}

// configureMesh reads who this node is and who it may link with. Off reads neither.
func (d *daemon) configureMesh(options daemonOptions) {
	if d.mesh.off {
		return
	}
	node := &nodeReader{read: readTailnetNode}
	d.mesh.self = func() (string, error) {
		self, err := node.get()
		return self.FQDN, err
	}
	d.mesh.trust = d.users.MeshTrust(node.get, options.MeshPeers)
	d.meshOn.Store(true)
	d.nudgeTimerSync()
}

// keepMesh dials every trusted peer daemon that holds no link from here, until done.
// The peer list and ports are host discovery's own.
func (d *daemon) keepMesh(done <-chan struct{}) {
	defer d.guard("mesh")
	ticker := time.NewTicker(meshPace.sweep)
	defer ticker.Stop()
	said := map[string]string{}
	var saidMu sync.Mutex
	for {
		d.sweepMesh(func(host, reason string) {
			saidMu.Lock()
			defer saidMu.Unlock()
			if said[host] != reason {
				said[host] = reason
				d.logf("no mesh link to %s: %s", host, reason)
			}
		})
		select {
		case <-done:
			d.mesh.closeAll()
			return
		case <-ticker.C:
		}
	}
}

func (d *daemon) sweepMesh(failed func(host, reason string)) {
	port := d.discovery.port()
	if port == "" || d.mesh.trust == nil {
		return
	}
	// One sweep at a time, so a send's own sweep never dials a peer twice.
	d.mesh.sweeping.Lock()
	defer d.mesh.sweeping.Unlock()
	self, peers, err := d.discovery.peers()
	if err != nil {
		return
	}
	var group sync.WaitGroup
	slots := make(chan struct{}, hostProbe.parallel)
	for _, peer := range peers {
		if strings.EqualFold(peer.FQDN, self) || d.mesh.dialedTo(peer.FQDN) {
			continue
		}
		if err := d.mesh.trust(peer); err != nil {
			continue
		}
		group.Add(1)
		slots <- struct{}{}
		go func() {
			defer group.Done()
			defer func() { <-slots }()
			if err := d.dialMesh(peer.FQDN, d.discovery.portFor(peer.FQDN, port)); err != nil {
				failed(shortName(peer.FQDN), err.Error())
			}
		}()
	}
	group.Wait()
}

// dialMesh opens a link to the daemon at fqdn and serves it until it drops. It sends no
// Origin, which is what tells a daemon from a page at the other end.
func (d *daemon) dialMesh(fqdn, port string) error {
	number, err := strconv.Atoi(port)
	if err != nil {
		return err
	}
	authority := net.JoinHostPort(fqdn, strconv.Itoa(number))
	ctx, cancel := context.WithTimeout(context.Background(), hostProbe.timeout)
	defer cancel()
	ws, response, err := websocket.Dial(ctx, "wss://"+authority+meshPath, &websocket.DialOptions{HTTPClient: d.mesh.client})
	if err != nil {
		if response != nil {
			return fmt.Errorf("it answered %d, so it predates the mesh or refuses this node", response.StatusCode)
		}
		return errors.New("no daemon answered")
	}
	ws.SetReadLimit(maxFrame)
	link := &meshLink{host: shortName(fqdn), fqdn: fqdn, dialed: true, calls: map[string]chan frame{},
		c: newWebsocketConn(context.Background(), ws), ping: ws.Ping}
	// Bounds the handshake, since the link's own reads must outlive any deadline.
	guard := time.AfterFunc(hostProbe.timeout, func() { _ = ws.CloseNow() })
	defer guard.Stop()
	if err := link.c.write(frame{Type: meshHello, Format: meshFormat, Version: version, Node: d.node,
		Features: meshFeatures, HostKind: string(d.hostKind())}); err != nil {
		return err
	}
	welcome, err := link.c.read()
	if err != nil {
		return fmt.Errorf("no mesh welcome: %w", err)
	}
	if welcome.Type != meshWelcome || welcome.Format != meshFormat {
		return fmt.Errorf("it did not speak %s: %s", meshFormat, clip(welcome.Error))
	}
	if welcome.Error != "" {
		link.shut()
		return fmt.Errorf("it refused: %s", clip(welcome.Error))
	}
	guard.Stop()
	link.version, link.node = welcome.Version, peerNode(welcome.Node)
	link.kind, link.features = welcome.HostKind, welcome.Features
	if err := d.mesh.hold(link); err != nil {
		link.shut()
		return nil
	}
	d.logf("mesh link to %s, build %s", link.host, clip(link.version))
	go func() {
		defer d.guard("mesh link")
		d.serveLink(link)
	}()
	return nil
}

// acceptMesh serves a peer daemon that dialed this one. The listener already admitted
// its device, so what is left is to tell a daemon from anything else on it.
func (d *daemon) acceptMesh(w http.ResponseWriter, r *http.Request, policy accessPolicy) {
	refuse := func(layer, reason string) { d.refuse(w, r, policy, layer, reason) }
	if d.mesh.off {
		refuse("origin", "this daemon's mesh is off")
		return
	}
	// A browser always sends Origin and a page cannot drop it, so no page can speak here.
	if _, sent := r.Header["Origin"]; sent {
		refuse("origin", "a web page may not open a mesh link")
		return
	}
	if !policy.remote && !forwarded(r) {
		refuse("ownership", "the mesh is between hosts, and this request came from this one")
		return
	}
	if d.fromThisHost(r, policy.remote) {
		refuse("ownership", "a process on this host may not speak as another host")
		return
	}
	host := ""
	if policy.device != nil {
		host = policy.device(r)
	}
	if host == "" {
		refuse("ownership", "tailscale names no device for this peer, so its messages could carry no host")
		return
	}
	if d.isSelfHost(host) {
		refuse("ownership", "a daemon holds no mesh link with its own node")
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(maxFrame)
	link := &meshLink{host: host, fqdn: d.sibling(host), calls: map[string]chan frame{},
		c: newWebsocketConn(context.Background(), ws), ping: ws.Ping}
	guard := time.AfterFunc(hostProbe.timeout, func() { _ = ws.CloseNow() })
	defer guard.Stop()
	hello, err := link.c.read()
	if err != nil || hello.Type != meshHello || hello.Format != meshFormat {
		_ = link.c.write(frame{Type: meshWelcome, Format: meshFormat, Error: "unsupported mesh format"})
		link.shut()
		return
	}
	guard.Stop()
	link.version, link.node = hello.Version, peerNode(hello.Node)
	link.kind, link.features = hello.HostKind, hello.Features
	// The write lock holds back any request on the new link until the welcome is out.
	link.c.mu.Lock()
	welcome := frame{Type: meshWelcome, Format: meshFormat, Version: version, Node: d.node,
		Features: meshFeatures, HostKind: string(d.hostKind())}
	held := d.mesh.hold(link)
	if held != nil {
		welcome.Error = held.Error()
	}
	line, err := encodeJSON(welcome)
	if err == nil {
		err = link.c.writeLine(line)
	}
	link.c.mu.Unlock()
	if held != nil || err != nil {
		d.logf("refused a mesh link: %v", errors.Join(held, err))
		link.shut()
		d.mesh.release(link)
		return
	}
	d.logf("mesh link from %s, build %s", link.host, clip(link.version))
	d.serveLink(link)
}

// serveLink reads and pings a held link until it drops.
func (d *daemon) serveLink(link *meshLink) {
	served := make(chan struct{})
	go func() {
		defer d.guard("mesh link")
		defer close(served)
		d.readLink(link)
	}()
	go d.watchReplicas(link, served)
	ticker := time.NewTicker(meshPace.ping)
	defer ticker.Stop()
	defer func() {
		link.shut()
		d.mesh.release(link)
		d.logf("mesh link with %s closed", link.host)
	}()
	for {
		select {
		case <-served:
			return
		case <-ticker.C:
			if !link.alive() {
				return
			}
		}
	}
}

// fromThisHost is whether the peer is a process here: one of this host's addresses, or a
// socket this daemon can name, writing Serve's headers itself (references/mesh.md).
func (d *daemon) fromThisHost(r *http.Request, direct bool) bool {
	remote, err := net.ResolveTCPAddr("tcp", r.RemoteAddr)
	if err != nil {
		return true
	}
	if direct {
		return d.mesh.here(remote)
	}
	if claimed := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Forwarded-For"))); claimed == nil || d.mesh.here(&net.TCPAddr{IP: claimed}) {
		return true
	}
	if !d.mesh.here(remote) {
		return false
	}
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	pids, err := d.peerLookup(remote, local)
	return err == nil && len(pids) > 0
}

// sibling is host's full tailnet name, taken to share this node's domain.
func (d *daemon) sibling(host string) string {
	if d.mesh.self == nil {
		return ""
	}
	self, err := d.mesh.self()
	_, domain, found := strings.Cut(strings.TrimSuffix(self, "."), ".")
	if err != nil || !found {
		return ""
	}
	return host + "." + domain
}

// readLink dispatches one link's frames. A request runs on its own goroutine, so a
// send waiting on delivery never stalls the replies and pongs behind it.
func (d *daemon) readLink(link *meshLink) {
	for {
		message, err := link.c.read()
		if err != nil {
			return
		}
		if message.Type == meshReply {
			link.resolveCall(message)
			continue
		}
		go func() {
			defer d.guard("mesh request")
			reply, answer := d.meshRequest(link, message)
			if !answer {
				return
			}
			reply.Type, reply.ID = meshReply, message.ID
			if err := link.c.write(reply); err != nil {
				d.logf("could not answer %s: %v", link.host, err)
			}
		}()
	}
}

// meshRequest is every frame type a peer may send. A new capability, file transfer
// first, is a new case here and not a second transport.
func (d *daemon) meshRequest(link *meshLink, message frame) (frame, bool) {
	switch message.Type {
	case meshSend:
		return d.meshDeliver(link, message), true
	case meshList:
		return frame{Remote: d.meshSeats(""), Placement: d.placementPointer(), SeatRoles: d.seatRoles}, true
	case meshStatus:
		return d.meshRead(message), true
	case meshPageStore:
		return d.meshReadStore(link, message), true
	case meshPageRemove:
		return d.meshRemovePage(link, message), true
	case meshPageOwner:
		return d.meshPublishedOwner(message), true
	case meshPageReply:
		return d.meshTakeReply(link, message), true
	case meshPageView:
		return d.meshCountView(link, message), true
	case meshPageViews:
		return d.meshServeViews(link), true
	case meshPageDirector:
		return d.meshTakeDirector(link, message), true
	case meshPinPresence:
		return d.meshPinPresent(link, message), true
	case meshClose, meshDrop, meshStash:
		return d.meshEnd(link, message), true
	case meshRedirect:
		return d.meshRedirected(link, message), true
	case meshBlocked:
		return d.meshBlockedNotice(link, message), true
	case meshFeedbackFile:
		return d.meshFeedbackServed(message), true
	case meshReplicaSync:
		return d.meshReplicaSynced(message), true
	case meshReplicaPush:
		return d.meshReplicaPushed(message), true
	case meshEvent:
		d.meshNotice(link, message)
		return frame{}, false
	}
	name, _ := json.Marshal(clip(message.Type))
	return frame{Error: fmt.Sprintf("this daemon has no mesh frame named %s", name), Code: exitUsage}, true
}
