package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	daemonTailnetPortEnv = "ATERM_DAEMON_TAILNET_PORT"
	defaultTailnetPort   = "7419"
	daemonPeerPortsEnv   = "ATERM_DAEMON_PEER_PORTS"
	daemonAllowTagsEnv   = "ATERM_DAEMON_ALLOW_TAGS"
	// daemonCanonicalPinRolesEnv is a comma list of roles. See daemon_canonical_pins.go.
	daemonCanonicalPinRolesEnv = "ATERM_DAEMON_CANONICAL_PIN_ROLES"
	// daemonPinAnchorEnv marks the host a person sits at. See daemon_pin_budget.go.
	daemonPinAnchorEnv      = "ATERM_DAEMON_PIN_ANCHOR"
	daemonAllowOwnersEnv    = "ATERM_DAEMON_ALLOW_OWNERS"
	daemonAllowOrigins      = "ATERM_DAEMON_ALLOW_ORIGINS"
	daemonPasskeyAppOrigins = "ATERM_DAEMON_PASSKEY_APP_ORIGINS"
	clientDirEnv            = "ATERM_CLIENT_DIR"
	// A whois answer is reused this long, so a page load's requests make one call.
	whoisTTL = time.Minute
)

// daemonTailnetCertDirEnv names a root-fetched tls.crt and tls.key directory, so the
// listener skips `tailscale cert` and needs no operator grant (COI-5382).
const daemonTailnetCertDirEnv = "ATERM_DAEMON_TAILNET_CERT_DIR"

// whoisRefusedTTL keeps a refusal just long enough for one page load to cost one
// whois, so a device tagged a moment ago is admitted on its next load.
var whoisRefusedTTL = 2 * time.Second

// defaultAllowTags mirrors the tailnet's SSH grant between physical devices,
// so admitting them grants nothing SSH does not. See docs/aterm-daemon.md.
var defaultAllowTags = []string{"tag:physical"}

// defaultAllowOrigins are hosted client pages that may open a session socket
// on the tailnet, besides the page the daemon serves itself.
var defaultAllowOrigins = []string{"https://coilyco.dev"}

// appOrigin is the Android app's webview, always allowed beside the configured
// pages, since ATERM_DAEMON_ALLOW_ORIGINS replaces the default.
const appOrigin = "https://tauri.localhost"

// desktopOrigin is the Treehouse Mac app's webview, served from a custom scheme
// a web page cannot send. Every other origin still needs https.
const desktopOrigin = "tauri://localhost"

var tailscaleBin = "tailscale"

// tailnetGate says whether the tailscale CLI may run without starting the
// tunnel. Platform files set it, and tests replace it.
var tailnetGate = platformTailnetGate

// tailnetBackoff paces listenTailnet retries, capped well above a login's
// settling time so a standing refusal costs one CLI call every few minutes.
var tailnetBackoff = struct{ first, max time.Duration }{2 * time.Second, 5 * time.Minute}

// tailnetProbe paces the self-probe, and `fails` in a row get the listener
// bound again. Why: .agents/skills/tooling-aterm-client/references/tailnet-access.md.
var tailnetProbe = struct {
	every, timeout time.Duration
	fails          int
}{30 * time.Second, 5 * time.Second, 2}

// vpnGate reads the first line of `scutil --nc status <service>`. No service
// means no macsys VPN, so the CLI cannot start one (docs/aterm-daemon.md).
func vpnGate(statusLine string) error {
	switch state := strings.TrimSpace(statusLine); state {
	case "Connected", "No service":
		return nil
	default:
		return fmt.Errorf("the Tailscale VPN is %q, and the tailscale CLI would start it", state)
	}
}

// This device's tailnet as a loopback welcome reports it.
const (
	tailnetUp      = "up"
	tailnetDown    = "down"
	tailnetUnknown = "unknown"
)

// localTailnetState reads this device's tailnet for a loopback welcome. Tests replace it.
var localTailnetState = platformTailnetState

// vpnState reads the same line as vpnGate. Down is only a VPN that is off or
// going off, since a page hearing it tells a person to turn Tailscale on.
func vpnState(statusLine string) string {
	switch strings.TrimSpace(statusLine) {
	case "Connected":
		return tailnetUp
	case "Disconnected", "Disconnecting":
		return tailnetDown
	default:
		return tailnetUnknown
	}
}

// tailscaleCommand is the only way the daemon builds a tailscale CLI call.
func tailscaleCommand(args ...string) (*exec.Cmd, error) {
	if err := tailnetGate(); err != nil {
		return nil, err
	}
	return exec.Command(tailscaleBin, args...), nil
}

// tailnetNode is this host as the tailnet names it.
type tailnetNode struct {
	FQDN  string
	IPv4  string
	Owner string
}

// tailnetPeer is the part of `tailscale whois` admission reads.
type tailnetPeer struct {
	Node struct {
		Tags []string `json:"Tags"`
		// ComputedName is the device's short name. Name is its MagicDNS name.
		ComputedName string `json:"ComputedName"`
		Name         string `json:"Name"`
	} `json:"Node"`
	UserProfile struct {
		LoginName string `json:"LoginName"`
	} `json:"UserProfile"`
}

func readTailnetNode() (tailnetNode, error) {
	command, err := tailscaleCommand("status", "--json")
	if err != nil {
		return tailnetNode{}, err
	}
	raw, err := command.Output()
	if err != nil {
		return tailnetNode{}, fmt.Errorf("tailscale status: %w", err)
	}
	var status struct {
		BackendState string `json:"BackendState"`
		Self         struct {
			DNSName      string   `json:"DNSName"`
			TailscaleIPs []string `json:"TailscaleIPs"`
			UserID       int64    `json:"UserID"`
			Tags         []string `json:"Tags"`
		} `json:"Self"`
		User map[string]struct {
			LoginName string `json:"LoginName"`
		} `json:"User"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return tailnetNode{}, fmt.Errorf("tailscale status: %w", err)
	}
	node := tailnetNode{FQDN: strings.TrimSuffix(status.Self.DNSName, ".")}
	// A tagged node has no owner. Tailscale lends it a login named after the
	// node, which no person's device carries.
	if len(status.Self.Tags) == 0 {
		node.Owner = status.User[strconv.FormatInt(status.Self.UserID, 10)].LoginName
	}
	for _, ip := range status.Self.TailscaleIPs {
		if parsed := net.ParseIP(ip); parsed != nil && parsed.To4() != nil {
			node.IPv4 = ip
			break
		}
	}
	if status.BackendState != "Running" {
		return tailnetNode{}, fmt.Errorf("the tailscale backend is %q, not Running", status.BackendState)
	}
	if node.FQDN == "" || node.IPv4 == "" || (node.Owner == "" && len(status.Self.Tags) == 0) {
		return tailnetNode{}, errors.New("tailscale reports no name, address, or owner for this node")
	}
	return node, nil
}

func tailscaleWhois(address string) (tailnetPeer, error) {
	command, err := tailscaleCommand("whois", "--json", address)
	if err != nil {
		return tailnetPeer{}, err
	}
	raw, err := command.Output()
	if err != nil {
		return tailnetPeer{}, fmt.Errorf("tailscale whois: %w", err)
	}
	var peer tailnetPeer
	if err := json.Unmarshal(raw, &peer); err != nil {
		return tailnetPeer{}, fmt.Errorf("tailscale whois: %w", err)
	}
	return peer, nil
}

// admitPeer lets in an untagged device whose owner login is one of owners, and a
// tagged device, which has no owner, only when it carries an allowed tag.
func admitPeer(peer tailnetPeer, owners, allowTags []string) error {
	if len(peer.Node.Tags) == 0 {
		login := peer.UserProfile.LoginName
		if login != "" && slices.ContainsFunc(owners, func(owner string) bool { return strings.EqualFold(owner, login) }) {
			return nil
		}
		return errors.New("that device belongs to another tailnet user")
	}
	for _, tag := range peer.Node.Tags {
		if slices.Contains(allowTags, tag) {
			return nil
		}
	}
	return fmt.Errorf("that device carries none of %s", strings.Join(allowTags, ", "))
}

// admittedOwners are the logins whose untagged devices attach: this node's own
// owner, which a tagged node has none of, and the configured ones.
func admittedOwners(node tailnetNode, allowOwners []string) []string {
	owners := slices.Clone(allowOwners)
	if node.Owner != "" {
		owners = append(owners, node.Owner)
	}
	return owners
}

// whoisAdmission asks tailscaled who a peer is and keeps each verdict briefly.
type whoisAdmission struct {
	whois     func(string) (tailnetPeer, error)
	allowTags []string
	mu        sync.Mutex
	cache     map[string]admissionVerdict
}

type admissionVerdict struct {
	err error
	// login is what Serve's Tailscale-User-Login carries for this peer, empty
	// for a tagged one, which Serve sends none for.
	login   string
	device  string
	expires time.Time
}

// deviceLabel is a peer's short name for a log line, never its address or tailnet suffix.
func deviceLabel(peer tailnetPeer) string {
	name := peer.Node.ComputedName
	if name == "" {
		name, _, _ = strings.Cut(peer.Node.Name, ".")
	}
	name = strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9') {
			return r
		}
		return -1
	}, name)
	if len(name) > 63 {
		name = name[:63]
	}
	return name
}

// device is the name whois last gave the peer at address, empty when none is cached.
func (a *whoisAdmission) device(address string) string {
	ip := address
	if host, _, err := net.SplitHostPort(address); err == nil {
		ip = host
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cache[ip].device
}

// judge admits the peer at address, an IP with or without a port.
func (a *whoisAdmission) judge(address string, owners []string) (login string, err error) {
	ip := address
	if host, _, splitErr := net.SplitHostPort(address); splitErr == nil {
		ip = host
	}
	a.mu.Lock()
	cached, ok := a.cache[ip]
	a.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.login, cached.err
	}
	peer, err := a.whois(address)
	if err == nil {
		err = admitPeer(peer, owners, a.allowTags)
	}
	if len(peer.Node.Tags) == 0 {
		login = peer.UserProfile.LoginName
	}
	ttl := whoisTTL
	if err != nil {
		ttl = whoisRefusedTTL
	}
	a.mu.Lock()
	if a.cache == nil {
		a.cache = map[string]admissionVerdict{}
	}
	a.cache[ip] = admissionVerdict{err: err, login: login, device: deviceLabel(peer), expires: time.Now().Add(ttl)}
	a.mu.Unlock()
	return login, err
}

// siblingPages judges an origin that is another node's page: peer names to
// addresses, and the daemon page ports besides 443. Zero admits no sibling.
type siblingPages struct {
	addresses func() (map[string]string, error)
	ports     []string
}

// addressBook reads peer name to tailnet address from tailscaled, and keeps the
// answer for whoisTTL. A failed read is not kept.
type addressBook struct {
	read    func() (map[string]string, error)
	mu      sync.Mutex
	book    map[string]string
	expires time.Time
}

func (a *addressBook) get() (map[string]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Now().Before(a.expires) {
		return a.book, nil
	}
	book, err := a.read()
	if err != nil {
		return nil, err
	}
	a.book, a.expires = book, time.Now().Add(whoisTTL)
	return book, nil
}

// parseTailnetAddresses maps each peer's lowercase tailnet name to its IPv4
// address. The name is the one tailscaled holds, never one a request supplies.
func parseTailnetAddresses(raw []byte) (map[string]string, error) {
	var status struct {
		Peer map[string]struct {
			DNSName      string   `json:"DNSName"`
			TailscaleIPs []string `json:"TailscaleIPs"`
		} `json:"Peer"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return nil, fmt.Errorf("tailscale status: %w", err)
	}
	book := map[string]string{}
	for _, peer := range status.Peer {
		name := strings.ToLower(strings.TrimSuffix(peer.DNSName, "."))
		for _, ip := range peer.TailscaleIPs {
			if parsed := net.ParseIP(ip); name != "" && parsed != nil && parsed.To4() != nil {
				book[name] = ip
				break
			}
		}
	}
	return book, nil
}

func readTailnetAddresses() (map[string]string, error) {
	command, err := tailscaleCommand("status", "--json")
	if err != nil {
		return nil, err
	}
	raw, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("tailscale status: %w", err)
	}
	return parseTailnetAddresses(raw)
}

// admits says whether origin is a page of a peer that admit lets in. Only a
// daemon's own ports count, so a peer's other web apps get nothing.
func (s siblingPages) admits(origin *url.URL, admit func(ip string) error) bool {
	if s.addresses == nil {
		return false
	}
	name := strings.ToLower(origin.Hostname())
	if port := origin.Port(); port != "" && port != "443" && !slices.Contains(s.ports, port) {
		return false
	}
	book, err := s.addresses()
	if err != nil {
		return false
	}
	ip, ok := book[name]
	return ok && admit(ip) == nil
}

// tailnetOrigin serves a websocket to the page the listener served itself, a
// configured hosted page, the Android and Mac apps, and a sibling node's page.
func tailnetOrigin(allowOrigins []string, sibling func(*url.URL) bool) func(*http.Request, *url.URL) bool {
	return func(r *http.Request, origin *url.URL) bool {
		if origin.Scheme+"://"+strings.ToLower(origin.Host) == desktopOrigin && origin.Path == "" {
			return true
		}
		if origin.Scheme != "https" {
			return false
		}
		site := "https://" + strings.ToLower(origin.Host)
		return strings.EqualFold(origin.Host, r.Host) || slices.Contains(allowOrigins, site) || site == appOrigin || sibling(origin)
	}
}

// tailnetPolicy asks tailscaled who each peer is, never the request, and opens a
// websocket to its own page, an admitted sibling's, and allowOrigins.
func tailnetPolicy(node tailnetNode, allowTags, allowOwners, allowOrigins []string, siblings siblingPages, whois func(string) (tailnetPeer, error)) accessPolicy {
	admission := &whoisAdmission{whois: whois, allowTags: allowTags}
	owners := admittedOwners(node, allowOwners)
	return accessPolicy{
		admit: func(r *http.Request) error {
			if host, _, err := net.SplitHostPort(r.Host); err != nil || !strings.EqualFold(host, node.FQDN) {
				return &refusal{"name", "open this daemon by its tailnet name"}
			}
			if _, _, err := net.SplitHostPort(r.RemoteAddr); err != nil {
				return err
			}
			_, err := admission.judge(r.RemoteAddr, owners)
			return err
		},
		origin: tailnetOrigin(allowOrigins, siblingJudge(siblings, admission, owners)),
		remote: true,
		device: func(r *http.Request) string { return admission.device(r.RemoteAddr) },
	}
}

// siblingJudge binds siblingPages to the admission a connecting device meets.
func siblingJudge(siblings siblingPages, admission *whoisAdmission, owners []string) func(*url.URL) bool {
	return func(origin *url.URL) bool {
		return siblings.admits(origin, func(ip string) error {
			_, err := admission.judge(ip, owners)
			return err
		})
	}
}

// admitsSummary names who tailnetPolicy lets in, for the listener's log line.
func admitsSummary(node tailnetNode, allowTags, allowOwners []string) string {
	who := fmt.Sprintf("untagged devices of %d owner logins", len(admittedOwners(node, allowOwners)))
	if node.Owner == "" && len(allowOwners) == 0 {
		who = "no untagged device, since this node is tagged and has no owner"
	}
	return strings.Join(allowTags, ", ") + " and " + who
}

// tailnetState is what the Sentry check-in reads: whether a tailnet listener is
// wanted, the one now bound, or why there is none.
type tailnetState struct {
	mu      sync.Mutex
	wanted  bool
	serving *tailnetServing
	reason  string
}

func (s *tailnetState) want() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wanted = true
}

func (s *tailnetState) set(serving *tailnetServing, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serving, s.reason = serving, reason
}

// tailnetHealth is nil when the listener completes a handshake, or none is wanted.
func (d *daemon) tailnetHealth(ctx context.Context) error {
	d.tailnet.mu.Lock()
	wanted, serving, reason := d.tailnet.wanted, d.tailnet.serving, d.tailnet.reason
	d.tailnet.mu.Unlock()
	switch {
	case !wanted:
		return nil
	case serving == nil:
		return fmt.Errorf("no tailnet listener: %s", reason)
	case serving.probe == nil:
		return nil
	}
	return serving.probe(ctx)
}

// tailnetServing is one bound tailnet listener and the two ways to tell it has
// gone bad: Serve returning, and a handshake against it failing.
type tailnetServing struct {
	server *http.Server
	// ended receives what ServeTLS returned.
	ended <-chan error
	// probe completes one TLS handshake against the listener.
	probe func(context.Context) error
}

// probeTailnetTLS dials address and completes a TLS handshake. Its errors name
// the half that failed: no connection, or a connection that cannot be served.
func probeTailnetTLS(ctx context.Context, address string, config *tls.Config) error {
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("no TCP connection to %s: %w", address, err)
	}
	defer raw.Close()
	if err := tls.Client(raw, config).HandshakeContext(ctx); err != nil {
		return fmt.Errorf("TCP connected to %s but the TLS handshake failed: %w", address, err)
	}
	return nil
}

// serveTailnetWhenUp binds with backoff, holds the listener until done closes,
// and binds a fresh one when it goes bad. It never changes Tailscale's state.
func (d *daemon) serveTailnetWhenUp(done <-chan struct{}, listen func() (*tailnetServing, error)) {
	defer d.guard("tailnet")
	delay, last := tailnetBackoff.first, ""
	for {
		serving, err := listen()
		if err == nil {
			d.tailnet.set(serving, "")
			finished := d.holdTailnet(done, serving)
			d.tailnet.set(nil, "rebinding")
			if finished {
				return
			}
			delay, last = tailnetBackoff.first, ""
			continue
		}
		d.tailnet.set(nil, err.Error())
		if reason := err.Error(); reason != last {
			d.logf("no tailnet listener yet, so other devices cannot attach, retrying: %v", err)
			last = reason
		}
		select {
		case <-done:
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, tailnetBackoff.max)
	}
}

// startedFrom is this file with symlinks resolved at start, since an upgrade repoints
// the launch path: .agents/skills/tooling-aterm-client/references/tailnet-access.md.
var startedFrom = resolveExecutable()

func resolveExecutable() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	return resolveExecutableAt(self)
}

func resolveExecutableAt(self string) string {
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		return resolved
	}
	return self
}

func fileGone(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// executableGone reports that the file this process runs from no longer exists,
// as after an upgrade removes the old Cellar version. macOS then drops its flows.
var executableGone = func() bool { return fileGone(startedFrom) }

// errExecutableReplaced is what runDaemon returns after stopping for a new build.
// It is not nil so the exit is non-zero and launchd restarts the daemon.
var errExecutableReplaced = errors.New("the binary this daemon started from was removed, so it stopped for launchd to start the installed one")

// holdTailnet closes the listener when it returns. It reports true when done
// closed, and false when the listener went bad and wants rebinding.
func (d *daemon) holdTailnet(done <-chan struct{}, serving *tailnetServing) bool {
	defer serving.server.Close()
	var tick <-chan time.Time
	if serving.probe != nil {
		ticker := time.NewTicker(tailnetProbe.every)
		defer ticker.Stop()
		tick = ticker.C
	}
	failed := 0
	for {
		select {
		case <-done:
			return true
		case err := <-serving.ended:
			d.logf("the tailnet listener stopped serving, binding a new one: %v", err)
			return false
		case <-tick:
			ctx, cancel := context.WithTimeout(context.Background(), tailnetProbe.timeout)
			err := serving.probe(ctx)
			cancel()
			if err == nil {
				failed = 0
				continue
			}
			if failed++; failed >= tailnetProbe.fails {
				if executableGone() {
					d.logf("the tailnet listener failed %d handshakes and this binary is gone from disk, so macOS drops its flows. Stopping for launchd to start the installed build: %v", failed, err)
					d.stopForReplacement()
					return true
				}
				d.logf("the tailnet listener failed %d handshakes in a row, binding a new one: %v", failed, err)
				return false
			}
		}
	}
}

// stopForReplacement ends the daemon the way a signal does, so the sessions go
// back to their holders for the next daemon to adopt, and marks the exit as a failure.
func (d *daemon) stopForReplacement() {
	d.replaced.Store(true)
	if d.stopServing != nil {
		d.stopServing()
	}
}

// fileCertificate serves a root job's pair, read again when an mtime moves.
// A half-swapped pair keeps the last good one until the next handshake.
type fileCertificate struct {
	certFile, keyFile string
	mu                sync.Mutex
	certMod, keyMod   time.Time
	current           *tls.Certificate
}

func (f *fileCertificate) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	certInfo, certErr := os.Stat(f.certFile)
	keyInfo, keyErr := os.Stat(f.keyFile)
	if certErr == nil && keyErr == nil && f.current != nil && certInfo.ModTime().Equal(f.certMod) && keyInfo.ModTime().Equal(f.keyMod) {
		return f.current, nil
	}
	cert, err := tls.LoadX509KeyPair(f.certFile, f.keyFile)
	if err != nil {
		if f.current != nil {
			return f.current, nil
		}
		return nil, err
	}
	if certErr == nil && keyErr == nil {
		f.certMod, f.keyMod = certInfo.ModTime(), keyInfo.ModTime()
	}
	f.current = &cert
	return f.current, nil
}

// rootFetchedCertificate loads the pair in dir and checks it names this node,
// so a job fetching for another name fails here, not in every browser.
func rootFetchedCertificate(dir, fqdn string) (*fileCertificate, error) {
	source := &fileCertificate{certFile: filepath.Join(dir, "tls.crt"), keyFile: filepath.Join(dir, "tls.key")}
	cert, err := source.get(nil)
	if err != nil {
		return nil, fmt.Errorf("no certificate from %s: %w", dir, err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, err
	}
	if err := leaf.VerifyHostname(fqdn); err != nil {
		return nil, fmt.Errorf("the certificate in %s does not name this node: %w", dir, err)
	}
	return source, nil
}

// listenTailnet serves HTTPS on this node's tailnet address, certified by tailscaled
// or by fetchedDir's files. A failure costs remote clients, never the daemon.
func (d *daemon) listenTailnet(port, certDir, fetchedDir string) (*tailnetServing, error) {
	node, err := readTailnetNode()
	if err != nil {
		return nil, err
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if fetchedDir != "" {
		source, err := rootFetchedCertificate(fetchedDir, node.FQDN)
		if err != nil {
			return nil, err
		}
		tlsConfig.GetCertificate = source.get
	} else {
		cert, err := fetchTailscaleCertificate(certDir, node)
		if err != nil {
			return nil, err
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(node.IPv4, port))
	if err != nil {
		return nil, err
	}
	server := &http.Server{
		Handler:   d.handler(d.users.TailnetPolicy(node)),
		TLSConfig: tlsConfig,
	}
	ended := make(chan error, 1)
	go func() { ended <- server.ServeTLS(listener, "", "") }()
	d.logf("serving https on this node's tailnet name, port %s, for %s", port, d.users.Admits(node))
	address, config := net.JoinHostPort(node.IPv4, port), &tls.Config{ServerName: node.FQDN, MinVersion: tls.VersionTLS12}
	return &tailnetServing{
		server: server,
		ended:  ended,
		probe:  func(ctx context.Context) error { return probeTailnetTLS(ctx, address, config) },
	}, nil
}

// fetchTailscaleCertificate runs `tailscale cert` as this user, which needs the
// tailscaled operator grant. The root-fetched files avoid it (COI-5382).
func fetchTailscaleCertificate(certDir string, node tailnetNode) (tls.Certificate, error) {
	if err := os.MkdirAll(certDir, 0o700); err != nil {
		return tls.Certificate{}, err
	}
	certFile, keyFile := filepath.Join(certDir, "tls.crt"), filepath.Join(certDir, "tls.key")
	command, err := tailscaleCommand("cert", "--cert-file", certFile, "--key-file", keyFile, node.FQDN)
	if err != nil {
		return tls.Certificate{}, err
	}
	if output, err := command.CombinedOutput(); err != nil {
		return tls.Certificate{}, fmt.Errorf("tailscale cert: %v: %s", err, strings.TrimSpace(string(output)))
	}
	return tls.LoadX509KeyPair(certFile, keyFile)
}

// defaultClientDir is ATERM_CLIENT_DIR, empty for the embedded client. No
// installed default: one outlived its binary and served a stale page.
func defaultClientDir() string {
	return strings.TrimSpace(os.Getenv(clientDirEnv))
}
