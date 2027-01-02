package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/coilyco/agentic-os/aos-cli/roles"
)

const (
	// A daemon with nothing to serve exits, so an upgraded binary takes over
	// at the next launch rather than an old one serving forever.
	daemonIdle = 5 * time.Minute
	// A launch-and-deliver message waits this long for its target to open.
	launchWait = 3 * time.Minute
	// A client that cannot take output this long is dropped, not waited on.
	clientWriteTimeout = 5 * time.Second
)

type daemon struct {
	mu sync.Mutex
	// host is this host's kind. See host_kind.go.
	host hostKindStore
	// placement is the configured weight for a hostless seat, nil to follow the kind.
	placement *int
	// node and contained are set once at start. See node.go.
	node      string
	contained bool
	// pageLinks is the one live link of each client page, by the name its hello gave.
	pageLinks map[string]*client
	// links resolves transcript refs, nil with no connector configured.
	links *linkResolver
	// linear lists, reads, comments on and moves records, nil with no connector.
	linear *linearRecords
	// discord lists channels for `#` completion, nil with no connector configured.
	discord *discordSource
	// previews reads web addresses' cards, nil when turned off.
	previews *previewer
	// seatLimit caps live seats, 0 for none. seatMu holds a check and its start (COI-4110).
	seatLimit int
	// canonicalPinRoles keep one canonical seat pinned (daemon_canonical_pins.go).
	canonicalPinRoles []string
	// pinAnchor and budget are the fleet pin budget's state (daemon_pin_budget.go).
	pinAnchor bool
	budget    pinBudget
	// seatUser is who seats run as, nil to run them as the daemon. See seat_user.go.
	seatUser  *seatUser
	seatRoles []string
	// hostAliases maps a typed `@host` to a daemon host, set once at start (COI-6009).
	hostAliases map[string]string
	// keeper opens a seat for each kept role that has none, nil when the host keeps none.
	keeper *seatKeeper
	// seatEnv is set once at start. See daemon_seatenv.go.
	seatEnv []string
	// guardShims leads every seat's PATH, never a terminal's (COI-5450).
	guardShims string
	// sessionWarn is the session root size past which a seat is warned, 0 for never.
	sessionWarn int64
	seatMu      sync.Mutex
	// sizePolicy picks whose box a PTY takes, empty for the default. See daemon_size.go.
	sizePolicy sizePolicy
	pins       pinStore
	notifyLog  notifyLog
	widgets    widgetStore
	timers     timerStore
	watches    watchStore
	watchPoll  sync.Mutex
	watchCreds watchCredentials
	events     eventReader
	acks       ackTable
	dismissals dismissalStore
	// dismissKick and dismissSyncDown serve daemon_dismissals_sync.go.
	dismissKick     chan struct{}
	dismissSyncDown bool
	// dismissedExpiry is how long a dismissed page is kept, 0 for never (COI-6270).
	dismissedExpiry time.Duration
	notes           noteStore
	// replica holds the sets this daemon shares with its mesh peers (replica_mesh.go).
	replica *replicas
	// widgetSet copies this host's widgets to its peers and theirs to it.
	widgetSet replicaSet
	// claudeUsage polls the plan's usage, and claudeSet shares which host reads which
	// account (COI-6434).
	claudeUsage claudeUsagePoller
	claudeSet   replicaSet
	// feedbackSet copies feedback reports to peers, so a seat there can file them.
	feedbackSet replicaSet
	// timerSet copies this host's pending timers to its peers, and claimSet says which
	// a peer took over (daemon_timers_mesh.go).
	timerSet, claimSet replicaSet
	timerSync          chan struct{}
	// settleUntil is a unix nano before which a long-late timer is held back. meshOn is
	// set once configureMesh has written the mesh's trust and name, which timers read.
	settleUntil atomic.Int64
	meshOn      atomic.Bool
	// keptHome holds the peer timers already logged as left with their home host.
	keptHome sync.Map
	// drafts is the stash, and draftAfter how long an untouched draft waits, 0 for never.
	drafts     draftStore
	draftAfter time.Duration
	github     *githubBroker
	sessions   map[string]*ptySession
	// searching runs transcript searches and keeps their parsed items (COI-3797).
	searching searchRunner
	// terminals are plain login shells. They sit in their own map so every walk
	// of sessions (send targets, roster, counts) skips them without a filter.
	terminals map[string]*ptySession
	// stageMu serializes finding or opening the terminal a stage types into.
	stageMu sync.Mutex
	// notifyLast is when each seat last notified, so a notify holds one per notifyGap.
	notifyMu   sync.Mutex
	notifyLast map[string]time.Time
	// logins are the operator logins this daemon is running. See daemon_login.go.
	logins loginDesk
	// coordinators is the last roster read for the push gate. daemon_gate.go
	coordinators coordinatorCache
	tokens       map[string]*ptySession
	orphans      []*pendingSend
	// orphanMu orders writes of the launching messages' file. See mail.go.
	orphanMu sync.Mutex
	// composed remembers each composer send by its client's id, so a retry is not typed
	// twice. composeMu guards it and the order it is trimmed in. See daemon_compose.go.
	composeMu     sync.Mutex
	composed      map[string]*composedSend
	composedOrder []string
	// inputSeen remembers each raw input frame by its client id. See daemon_inputid.go.
	inputMu    sync.Mutex
	inputSeen  map[string]seenInput
	inputOrder []string
	// seen is what each seat last listed, name to ref, and retired when each ended name
	// left the pool. See daemon_names.go.
	seen    map[string]map[string]string
	retired map[string]time.Time
	asks    map[string]*pendingAsk
	secrets secretBook
	// asksPath is where pending questions are kept, empty for in memory only.
	asksMu    sync.Mutex
	asksPath  string
	grants    *grantStore
	askWait   time.Duration
	clientDir string
	clientFS  fs.FS
	// socket is the path this daemon listens on, which a seat it spawns is told (COI-3559).
	socket string
	// holdDir is where each session's holder keeps its socket. A restarted
	// daemon adopts what it finds there.
	holdDir string
	// imageRoot holds each seat's uploaded images. Empty means this daemon takes
	// none and does not offer image-upload.
	imageRoot string
	// imageBudget is the most bytes of uploads one seat keeps. See daemon_image.go.
	imageBudget int64
	// fileMax is the most bytes one uploaded file holds. See daemon_file_upload.go.
	fileMax int64
	// mediaRoot holds each seat's shared files, beside the socket like imageRoot. Empty
	// means this daemon keeps none and does not offer media.
	mediaRoot string
	// mediaWatchers are the clients subscribed to media, guarded by mu.
	mediaWatchers map[*conn]*client
	// endedMedia are ended seats' kept files, by directory name. See daemon_media_keep.go.
	mediaKeepMu sync.Mutex
	endedMedia  map[string]*endedRing
	// artifactDir keeps standing artifacts across a restart, empty for none.
	artifactDir string
	// published is the seat that published each page, by page id, guarded by publishedMu.
	publishedMu sync.Mutex
	published   map[string]publishedPage
	// shareWatch tells a seat how its public link requests ended (COI-5733).
	shareWatch shareWatcher
	// views counts each page opened by a person here, by page id, guarded by viewsMu.
	viewsMu    sync.Mutex
	viewCounts map[string]pageViews
	// feedbackDir keeps each feedback report. It sits in the state directory and not
	// beside the socket, since /tmp is cleared daily. Empty means none is taken.
	feedbackDir string
	// pages publishes to the Treehouse pages host, nil when none is configured.
	pages *pagesClient
	// pageLink is the client address a page's URL is built on, nil for none.
	pageLink *url.URL
	// treehouse is the broker link once the daemon holds a Treehouse certificate, which
	// host_name reissues through. A provisioned daemon sets it late, from a goroutine.
	treehouse atomic.Pointer[brokerLink]
	// identityLock holds the one broker dial of this identity directory (COI-6015).
	identityLock atomic.Pointer[os.File]
	feedback     feedbackState
	// shimDir holds the `open` shims a seat's PATH leads with, empty for none.
	shimDir string
	// openers are the clients subscribed to open_url, guarded by mu.
	openers map[*conn]bool
	// menuWatchers are the clients subscribed to menus, guarded by mu.
	menuWatchers map[*conn]*client
	tailnet      tailnetState
	// awake holds the OS sleep assertion while a seat runs, nil in tests. keepawake.go
	awake *keepAwake
	// loopbackAddr is where the loopback listener bound, empty while it is not
	// serving. A session's Playwright reaches its browser there.
	loopbackAddr string
	// agents are the CDP connections sessions' Playwright hold to their browsers.
	agents cdpProxies
	// discovery answers the hosts frame.
	discovery *hostDiscovery
	// mesh is the links to other hosts' daemons. See mesh.go.
	mesh *meshNet
	// capture sends panics to Sentry, nil without a DSN. Set before goroutines start.
	capture *sentryCapture
	// ledgerDir holds a record per session for `treectl resume`. Empty keeps none.
	ledgerDir string
	// ledgerMu keeps a record's write and its end stamp in one order, however
	// fast the child exits.
	ledgerMu sync.Mutex
	// ended remembers how recent sessions exited, so a window that was
	// disconnected when its session ended still learns the code.
	ended map[string]endedSession
	// dead is the reopenable dead seats the sessions frames carry. See daemon_dead.go.
	dead []deadSeat
	// unadopted counts holders that answered and still failed adoption.
	unadopted atomic.Int32
	// claims holds a granted pool name until its spawn arrives or the hold lapses,
	// so two launches at once never settle on one name.
	claims      map[string]time.Time
	subscribers map[*conn]*client
	// idleClients are the unlocked remote devices the idle sweep watches, guarded by mu.
	idleClients map[*client]struct{}
	idleLimit   time.Duration
	// loopbackUnlock makes a browser on this host unlock before it types. COI-3569.
	loopbackUnlock bool
	// pushMu orders roster pushes, so a delta never overtakes the one before it.
	pushMu sync.Mutex
	// noticeMu makes a notice's keep and fanout one step, and a subscriber's register and
	// unseen snapshot one step, so a notice is live or replayed, never both.
	noticeMu   sync.Mutex
	conns      int
	lastActive time.Time
	processes  func() ([]processEntry, error)
	// users is every question of who a person is. See users.go.
	users userManagement
	// peerLookup names the processes holding a local TCP peer's end.
	peerLookup func(remote, local net.Addr) ([]int, error)
	roster     func(context.Context) (listedRoster, error)
	launch     func(role, seat string) error
	// launchAt is launch at a level the sender chose, used only when one was named.
	launchAt func(role, seat, effort string) error
	// replyOpen bounds the wait for a seat opened for a reply, zero for launchWait.
	replyOpen time.Duration
	// reopen resumes a closed seat from its ledger entry, and entries reads the ledger.
	reopen  func(ledgerEntry) error
	entries func() []ledgerEntry
	// browsers holds a session's streamed Chromium. browserLaunch replaces the
	// real one in tests.
	browsers      browserHub
	browserLaunch browserLauncher
	// browserProbe paces the hung-page probe, zero fields taking the defaults.
	browserProbe browserProbePace
	logf         func(string, ...any)
	refused      refusalLog
	// recoverShadow asks aos what a lost seat's shadow left behind. Nil in tests.
	recoverShadow func(old, successor, harness string) (string, error)
	// finishShadow collects an ended session's native shadow. Nil in tests.
	finishShadow func(pid int)

	// apps is the per-session MCP Apps gateway and the views it captured.
	apps appsState

	// replaced is set when the daemon stops because its binary was removed.
	replaced atomic.Bool
	// stopServing closes the main listener, which is how a signal stops the daemon.
	stopServing func()
}

func newDaemon(logf func(string, ...any)) *daemon {
	d := &daemon{
		imageBudget:     defaultImageBudget,
		dismissedExpiry: defaultDismissedExpiry,
		fileMax:         defaultFileMax,
		sessions:        map[string]*ptySession{},
		terminals:       map[string]*ptySession{},
		tokens:          map[string]*ptySession{},
		composed:        map[string]*composedSend{},
		asks:            map[string]*pendingAsk{},
		widgets:         widgetStore{kick: make(chan struct{}, 1)},
		seen:            map[string]map[string]string{},
		retired:         map[string]time.Time{},
		grants:          newGrantStore(),
		ended:           map[string]endedSession{},
		claims:          map[string]time.Time{},
		askWait:         defaultAskWait,
		subscribers:     map[*conn]*client{},
		idleClients:     map[*client]struct{}{},
		lastActive:      time.Now(),
		clientFS:        embeddedClient(),
		processes:       func() ([]processEntry, error) { return processLister() },
		peerLookup:      tcpPeerPIDs,
		roster:          launchableRoster,
		launch:          launchRole,
		launchAt:        launchRoleAt,
		reopen:          reopenSeat,
		entries:         func() []ledgerEntry { return readLedger(ledgerDir()) },
		discovery:       newHostDiscovery(),
		mesh:            newMeshNet(),
		timerSync:       make(chan struct{}, 1),
		replica:         newReplicas(),
		logf:            logf,
	}
	d.timers.changed = d.nudgeTimerSync
	d.users = newLocalUsers(d.userHost())
	d.notes.init()
	d.notes.set.remote = func([]replicaEntry) { d.notesReplicated() }
	d.registerReplica(&d.notes.set)
	d.widgetSet.name, d.widgetSet.tombstones = "widgets", maxWidgetTombstones
	d.widgetSet.remote = d.widgetsReplicated
	d.registerReplica(&d.widgetSet)
	d.claudeSet.name, d.claudeSet.tombstones = claudeUsageSetName, 16
	d.registerReplica(&d.claudeSet)
	d.feedbackSet.name = "feedback"
	d.feedbackSet.remote = d.feedbackReplicated
	d.registerReplica(&d.feedbackSet)
	d.timerSet.name, d.timerSet.tombstones = "timers", maxTimerTombstones
	d.registerReplica(&d.timerSet)
	d.claimSet.name, d.claimSet.tombstones = "timer-claims", maxTimerTombstones
	d.claimSet.remote = func([]replicaEntry) { d.nudgeTimerSync() }
	d.registerReplica(&d.claimSet)
	return d
}

// daemonRoleTable is the role list the daemon's roster reads. Nil reads the embedded
// roles.json, and a test sets it because the daemon builds its own deps.
var daemonRoleTable func() (roles.Document, error)

// launchableRoster is `treectl --list --json` for a client that cannot shell
// out. It is read per request, since the read is fast and roles turn over.
func launchableRoster(ctx context.Context) (listedRoster, error) {
	deps := systemDeps()
	deps.notice = nil
	deps.roles = daemonRoleTable
	document, err := loadRoster(deps)
	if err != nil {
		return listedRoster{}, err
	}
	return listRosterWithProfiles(ctx, deps, envOr("AOS_BIN", defaultAOSBin), document, os.Stderr), nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

// daemonOptions is what the daemon verb takes. An empty address or port turns
// that listener off.
type daemonOptions struct {
	// MeshOff keeps this daemon out of the mesh, and MeshPeers names peers to link with
	// besides those admitted to attach. See mesh.go.
	MeshOff     bool
	MeshPeers   []string
	Socket      string
	Websocket   string
	TailnetPort string
	// TailnetCertDir holds a root-fetched cert pair, empty to run `tailscale cert`.
	TailnetCertDir string
	// PeerPorts maps a peer name to the port its daemon listens on, for host discovery.
	PeerPorts map[string]string
	AllowTags []string
	// AllowOwners are tailnet logins whose untagged devices attach, besides this
	// node's own owner, which a tagged node has none of.
	AllowOwners []string
	// AllowOrigins are hosted client pages, like https://coilyco.dev.
	AllowOrigins []string
	// PasskeyAppOrigins are the android:apk-key-hash: origins of installed apps that
	// may assert the passkey through Credential Manager (COI-6530).
	PasskeyAppOrigins []string
	ClientDir         string
	Idle              time.Duration
	// EndSessions ends every session when the daemon stops. By default they
	// keep running in their holders for the next daemon to adopt.
	EndSessions bool
	// SentryDSN turns on check-ins and panic capture, empty for none. Never logged.
	SentryDSN string
	// VAPIDKey turns on Web Push, empty for none. Never logged.
	VAPIDKey string
	// ApproveEnrollments sends a personal host's mint to approval (COI-4014).
	ApproveEnrollments bool
	// Placement weighs this host for a seat started with no host, nil to follow the kind.
	Placement *int
	// Node replaces the boot id as this daemon's machine, empty to read it.
	Node string
	// ResumeWindow is how long a remote device's unlock outlives its dropped
	// connection, and ResumeUntilClose lifts the limit. Neither keeps it on one connection.
	ResumeWindow     time.Duration
	ResumeUntilClose bool
	// IdleLock is how long a remote device stays unlocked with no action, 0 for no limit.
	IdleLock time.Duration
	// LoopbackUnlock asks a browser on this host for an unlock before it types.
	LoopbackUnlock bool
	// DraftStashAfter stashes a draft left untouched this long, 0 for never (COI-5489).
	DraftStashAfter time.Duration
	// SeatLimit is the most live seats this host runs, 0 for no limit (COI-4110).
	SeatLimit int
	// SeatRoles names the only roles this host runs, empty for any (COI-4764).
	SeatRoles []string
	// CanonicalPinRoles names the roles whose one canonical seat this host keeps pinned.
	CanonicalPinRoles []string
	// PinAnchor says a person sits at this host, so its canonical pin follows their typing
	// and the other hosts' follow its word (daemon_pin_budget.go).
	PinAnchor bool
	// HostAliases maps a typed `@host` to a daemon host name, none when unset.
	HostAliases map[string]string
	// KeepSeats names the roles this host keeps one live seat of, empty for none (COI-5052).
	KeepSeats []string
	// SeatEnv names what a seat takes from the daemon when its launcher lacks it.
	SeatEnv []string
	// SeatUser is "uid:gid" to run seats as, empty to run them as the daemon. SeatProof
	// is one command run as that user at start, its output logged. See seat_user.go.
	SeatUser  string
	SeatProof string
	// GuardShims leads every seat's PATH with its directory, empty for none.
	GuardShims string
	// SessionWarnGB is the session root size, in GiB, past which a seat is warned, 0 for
	// never (COI-4808).
	SessionWarnGB int
	// ImageBudget is the bytes of uploads one seat keeps, 0 for the default.
	ImageBudget int64
	// FileMax is the bytes one uploaded file holds, 0 for the default.
	FileMax int64
	// DismissedExpiry is how long a dismissed page is kept before it is removed, 0 for
	// never (COI-6270).
	DismissedExpiry time.Duration
	// AutoReopen reopens the seats a restart ended, when the daemon starts. The zero
	// value is off (COI-6291).
	AutoReopen autoReopenSettings
	// PtySize is whose box a session's PTY takes, empty for latest.
	PtySize sizePolicy
	// LinksFile names the connectors that resolve refs, empty for none (COI-4760).
	LinksFile string
	// LinearFile names the connector for Linear records, empty for none (COI-5988).
	LinearFile string
	// DiscordFile names the Discord connector, empty for none (COI-4811).
	DiscordFile string
	// LinkPreviews fetches cards for web addresses, never from LinkPreviewSkip (COI-4809).
	LinkPreviews    bool
	LinkPreviewSkip []string
	// WidgetURLs lets the daemon fetch a url widget, and WidgetInventory is the
	// mcporter.json an mcp widget reads, empty for none. widgetNet is a test's network.
	WidgetURLs      bool
	WidgetInventory string
	// ClaudeUsage lets the daemon read this host's Claude plan usage.
	ClaudeUsage bool
	widgetNet   previewNet
	// PasskeysFrom makes this daemon a replica that follows a published passkey file.
	PasskeysFrom string
	// Treehouse turns on the brokered path. See treehouse_broker.go.
	Treehouse treehouseOptions
	// Stop ends the daemon when closed, as a signal does. A test's handle.
	Stop <-chan struct{}
	// tailnetListen replaces the tailnet bind, so a test needs no Tailscale.
	tailnetListen func() (*tailnetServing, error)
}

// watcherGrace bounds how long a stopping daemon waits for its background loops.
const watcherGrace = 5 * time.Second

// awaitWatchers waits for group's loops, up to grace, so a loop's last read comes before
// what runs next (COI-6300). The grace keeps a stuck loop from holding the exit.
func awaitWatchers(group *sync.WaitGroup, grace time.Duration) {
	done := make(chan struct{})
	go func() {
		group.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(grace):
	}
}

// runDaemon holds the lock, owns the socket, and serves until idle. A second
// daemon finding the lock held exits cleanly, which settles a start race.
func runDaemon(options daemonOptions, stderr io.Writer) error {
	socket, idle := options.Socket, options.Idle
	dir := filepath.Dir(socket)
	seat, err := parseSeatUser(options.SeatUser)
	if err == nil && seat != nil {
		err = seatUserSupported()
	}
	if err != nil {
		return err
	}
	if seat != nil {
		err = ensureSeatSocketDir(dir, seat)
	} else {
		err = ensureSocketDir(dir)
	}
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, filepath.Base(socket)+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fmt.Fprintf(stderr, "aterm daemon: another daemon holds %s\n", socket)
		return nil
	}
	_ = os.Remove(socket)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		_ = listener.Close()
		return err
	}
	if seat != nil {
		if err := shareSocket(socket, seat); err != nil {
			_ = listener.Close()
			return err
		}
	}
	logf := func(format string, args ...any) {
		fmt.Fprintf(stderr, "%s aterm daemon: %s\n", time.Now().UTC().Format(time.RFC3339), fmt.Sprintf(format, args...))
	}
	d := newDaemon(logf)
	d.dismissedExpiry = options.DismissedExpiry
	d.socket = socket
	d.seatUser = seat
	if seat != nil && options.SeatProof != "" {
		go seat.proof(options.SeatProof, logf)
	}
	if options.SentryDSN != "" {
		if d.capture, err = newSentryCapture(options.SentryDSN, hostName(), version); err != nil {
			logf("no Sentry error capture: %v", err)
		} else {
			defer d.capture.flush()
			defer d.guard("daemon")
		}
	}
	d.users = openLocalUsers(d.userHost(), options)
	d.holdDir = filepath.Join(dir, "hold")
	// Beside the socket, the one directory every seat that reaches the daemon shares.
	d.imageRoot = filepath.Join(dir, "images")
	d.mediaRoot = filepath.Join(dir, "media")
	d.installShims(filepath.Join(dir, shimDirName))
	d.ledgerDir = ledgerDir()
	if ledgerGuard == nil {
		d.finishShadow = shadowReleaser(logf)
		d.recoverShadow = shadowRecovery
	}
	d.loadRetired(time.Now())
	pruneLedger(d.ledgerDir, time.Now())
	// Before the holders are adopted, whose kept mail may carry a due timer.
	if d.ledgerDir != "" {
		if err := d.timers.load(filepath.Join(filepath.Dir(d.ledgerDir), timersFile)); err != nil {
			logf("seat timers: %v", err)
		}
		d.loadTimerReplicas()
		if err := d.watches.load(filepath.Join(filepath.Dir(d.ledgerDir), watchesFile)); err != nil {
			logf("seat watches: %v", err)
		}
	}
	logf("serving %s as pid %d, build %s", socket, os.Getpid(), version)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(stop)
	d.stopServing = func() { _ = listener.Close() }
	go func() {
		select {
		case <-stop:
		case <-options.Stop:
		}
		_ = listener.Close()
	}()
	contextDone := make(chan struct{})
	var watchers sync.WaitGroup
	defer awaitWatchers(&watchers, watcherGrace)
	defer close(contextDone)
	watchers.Go(func() { d.watchContext(contextDone, contextEvery) })
	watchers.Go(func() { d.watchDeltas(contextDone) })
	if d.idleLimit > 0 {
		watchers.Go(func() { d.watchIdleLimit(contextDone) })
	}
	if d.users.PushEnabled() {
		watchers.Go(func() { d.users.WatchWaiting(contextDone, pushWatchEvery) })
	}
	d.adoptHolders()
	if n := d.unadopted.Load(); n > 0 {
		logf("%d holder(s) could not be adopted, so no seat is marked dead until a restart", n)
	}
	d.loadConversations()
	// After the holders are adopted, since a question is kept only for a live seat.
	if d.ledgerDir != "" {
		d.loadAsks(filepath.Join(filepath.Dir(d.ledgerDir), asksFile))
	}
	watchers.Go(func() { d.watchTimers(contextDone, timerEvery) })
	watchers.Go(func() { d.watchEvents(contextDone, watchEvery) })
	d.sweepDead()
	d.refreshDead()
	watchers.Go(func() { d.watchDead(contextDone, deadSweepEvery) })
	startedAt := time.Now()
	watchers.Go(func() { d.watchAutoReopen(contextDone, options.AutoReopen, startedAt, autoReopenEvery) })
	watchers.Go(func() { d.watchBlocked(contextDone, blockedEvery) })
	if d.finishShadow != nil {
		watchers.Go(func() { d.watchShadows(contextDone, snapshotEvery(logf), shadowSnapshot) })
	}
	d.sweepImages()
	d.restoreMedia(time.Now())
	watchers.Go(func() { d.watchEndedMedia(contextDone, endedMediaSweep) })
	if d.ledgerDir != "" {
		if err := d.host.load(filepath.Join(filepath.Dir(d.ledgerDir), hostKindFile)); err != nil {
			logf("host kind reads as personal: %v", err)
		}
		if err := d.pins.load(filepath.Join(filepath.Dir(d.ledgerDir), pinsFile)); err != nil {
			logf("pins start empty: %v", err)
		}
		if err := d.notifyLog.load(filepath.Join(filepath.Dir(d.ledgerDir), notifyLogFile)); err != nil {
			logf("notifications start empty: %v", err)
		}
		if err := d.widgets.load(filepath.Join(filepath.Dir(d.ledgerDir), widgetsFile)); err != nil {
			logf("widgets start empty: %v", err)
		}
		d.loadWidgetsReplica()
		d.loadClaudeUsage()
		if err := d.dismissals.load(filepath.Join(filepath.Dir(d.ledgerDir), pageDismissalsFile)); err != nil {
			logf("no page starts dismissed: %v", err)
		}
		if d.pages != nil {
			d.dismissKick = make(chan struct{}, 1)
			watchers.Go(func() { d.watchDismissals(contextDone, dismissalsSyncEvery) })
		}
		d.loadNotes(logf)
		if err := d.drafts.load(filepath.Join(filepath.Dir(d.ledgerDir), draftsFile)); err != nil {
			logf("stashed drafts: %v", err)
		}
		d.artifactDir = filepath.Join(filepath.Dir(d.ledgerDir), "artifacts")
		d.feedbackDir = filepath.Join(filepath.Dir(d.ledgerDir), "feedback")
		d.sweepFeedback()
		d.loadFeedbackReplica()
		d.handWaitingFeedback()
		watchers.Go(func() { d.watchFeedback(contextDone) })
	}
	d.restoreArtifacts()
	d.restorePublished()
	d.restoreViews()
	if d.dismissedExpiry > 0 {
		watchers.Go(func() { d.watchDismissedExpiry(contextDone, dismissedExpirySweep) })
	}
	if os.Getenv(keepAwakeEnv) != "off" {
		// After the host kind loads and holders are adopted. Under mu, since an adopted
		// seat ending nudges from its own goroutine.
		awake := newKeepAwake(acquireAwake, func() bool { return d.hostKind() == hostPersonal }, d.seatCount, logf)
		d.mu.Lock()
		d.awake = awake
		d.mu.Unlock()
		watchers.Go(func() { awake.run(contextDone) })
		d.onHostKind(func(hostKind) { awake.nudge() })
	}
	d.clientDir = options.ClientDir
	if options.LinksFile != "" {
		links, err := loadLinks(options.LinksFile, logf)
		if err != nil {
			logf("refs in a transcript stay plain text: %v", err)
		}
		d.links = links
		if d.ledgerDir != "" {
			links.keep(filepath.Join(filepath.Dir(d.ledgerDir), linkStoreFile))
		}
		defer links.close()
	}
	if options.LinearFile != "" {
		linear, err := loadLinear(options.LinearFile, logf)
		if err != nil {
			logf("Linear records stay in the Linear app: %v", err)
		}
		if linear != nil {
			linear.links = d.links
		}
		d.linear = linear
		defer linear.close()
	}
	if options.DiscordFile != "" {
		discord, err := loadDiscord(options.DiscordFile, logf)
		if err != nil {
			logf("no Discord channel list: %v", err)
		}
		d.discord = discord
		defer discord.close()
	}
	if options.LinkPreviews {
		d.previews = newPreviewer(options.LinkPreviewSkip, previewNet{})
	}
	d.widgets.inventory = options.WidgetInventory
	if options.WidgetURLs {
		d.widgets.web = newPreviewer(nil, options.widgetNet)
	}
	watchers.Go(func() { d.watchWidgets(contextDone, widgetTick) })
	if options.ClaudeUsage {
		d.claudeUsage.enable()
		watchers.Go(func() { d.watchClaudeUsage(contextDone) })
	} else {
		d.dropUsageWidget("the poll is turned off")
	}
	d.placement = options.Placement
	d.node, d.contained = nodeKey(options.Node), inContainer()
	d.seatLimit, d.seatRoles = options.SeatLimit, options.SeatRoles
	d.canonicalPinRoles, d.pinAnchor = options.CanonicalPinRoles, options.PinAnchor
	// After adoption, the pins load and this line, or it sees no roles and no set.
	d.reconcileCanonicalPins()
	d.hostAliases = options.HostAliases
	d.idleLimit = options.IdleLock
	d.loopbackUnlock = options.LoopbackUnlock
	d.draftAfter = options.DraftStashAfter
	d.seatEnv = options.SeatEnv
	d.guardShims = options.GuardShims
	d.sessionWarn = int64(options.SessionWarnGB) << 30
	if options.ImageBudget > 0 {
		d.imageBudget = options.ImageBudget
	}
	if options.FileMax > 0 {
		d.fileMax = options.FileMax
	}
	d.sizePolicy = options.PtySize
	d.discovery.port = func() string { return options.TailnetPort }
	d.discovery.peerPorts = options.PeerPorts
	treehouseCtx, stopTreehouse := context.WithCancel(context.Background())
	defer stopTreehouse()
	d.startTreehouse(treehouseCtx, options.Treehouse)
	d.mesh.off = options.MeshOff
	d.configureMesh(options)
	if len(options.KeepSeats) > 0 {
		d.keeper = newSeatKeeper(options.KeepSeats, d.neighborSeatOf, time.Now())
	}
	if options.Websocket != "" {
		server, err := d.listenWebsocket(options.Websocket)
		if err != nil {
			logf("no websocket, so browser clients cannot attach: %v", err)
		} else {
			defer server.Close()
		}
	}
	checkInDone := make(chan struct{})
	defer close(checkInDone)
	if options.SentryDSN != "" {
		d.startSentryCheckIns(options.SentryDSN, checkInDone)
	}
	if options.TailnetPort != "" {
		d.tailnet.want()
		done := make(chan struct{})
		defer close(done)
		listen := options.tailnetListen
		if listen == nil {
			listen = func() (*tailnetServing, error) {
				return d.listenTailnet(options.TailnetPort, filepath.Join(dir, "tailnet"), options.TailnetCertDir)
			}
		}
		go d.serveTailnetWhenUp(done, listen)
		if !d.mesh.off {
			go d.keepMesh(done)
			go d.keepTimerSync(done)
			go d.keepPinBudget(done)
		}
	}
	go d.watchIdle(listener, idle)
	stopKeeper := d.startKeeper()
	for {
		raw, err := listener.Accept()
		if err != nil {
			break
		}
		go d.serve(raw)
	}
	// Before the sessions are let go, or their absence would read as seats to open.
	stopKeeper()
	_ = os.Remove(socket)
	d.awake.drop()
	d.browsers.closeAll()
	d.closeApps()
	if options.EndSessions {
		d.endAll()
	} else {
		d.letGoAll()
	}
	d.users.HandOff()
	logf("stopped")
	if d.replaced.Load() {
		return errExecutableReplaced
	}
	return nil
}

func (d *daemon) watchIdle(listener net.Listener, idle time.Duration) {
	defer d.guard("idle")
	for range time.Tick(time.Second) {
		d.expireOrphans(time.Now())
		d.mu.Lock()
		quiet := idle > 0 && len(d.sessions) == 0 && len(d.terminals) == 0 && d.conns == 0 && time.Since(d.lastActive) > idle
		d.mu.Unlock()
		// A pending timer has nobody else to fire it.
		quiet = quiet && d.timers.count() == 0 && !d.widgets.scheduled() && d.keeper == nil
		if quiet {
			d.logf("idle for %s with no session, exiting", idle)
			_ = listener.Close()
			return
		}
	}
}

// adoptHolders takes over the sessions a earlier daemon left running. A socket
// nobody answers is a holder that ended, so it is removed.
func (d *daemon) adoptHolders() {
	d.reapBrowsers()
	if err := ensureSocketDir(d.holdDir); err != nil {
		d.logf("no holder directory, so earlier sessions are not adopted: %v", err)
		return
	}
	sockets, _ := filepath.Glob(filepath.Join(d.holdDir, "*.sock"))
	for _, socket := range sockets {
		s, err := d.connectHolder(socket, true)
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, os.ErrNotExist) {
				d.logf("dropped %s, no holder answers there", filepath.Base(socket))
				_ = os.Remove(socket)
				_ = os.Remove(strings.TrimSuffix(socket, ".sock") + ".log")
				continue
			}
			d.logf("could not adopt %s: %v", filepath.Base(socket), err)
			d.unadopted.Add(1)
			continue
		}
		d.mu.Lock()
		if d.sessions[s.name] != nil || d.terminals[s.name] != nil {
			d.mu.Unlock()
			d.logf("holder %s names a session already adopted, left alone", filepath.Base(socket))
			s.letGo()
			continue
		}
		if s.kind == kindTerminal {
			d.terminals[s.name] = s
		} else {
			d.sessions[s.name] = s
			d.tokens[s.token] = s
			d.awake.nudge()
		}
		d.mu.Unlock()
		d.restoreGateways(s)
		s.watch()
		d.logf("adopted %s as pid %d", s.name, s.pid)
		if s.kind != kindTerminal {
			go s.repaint()
		}
	}
	d.restoreMail()
	d.pushSessions()
}

// letGoAll detaches from every session and leaves each one running.
func (d *daemon) seatCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.sessions)
}

func (d *daemon) letGoAll() {
	for _, s := range d.everySession() {
		s.letGo()
	}
}

func (d *daemon) endAll() {
	// Together, since each may spend its typed-exit grace before the signal.
	var group sync.WaitGroup
	for _, s := range d.everySession() {
		group.Go(func() {
			s.end()
			// done closes before forget stamps the ledger, so a stop waits on that (COI-3796).
			select {
			case <-s.forgotten:
			case <-time.After(forgetGrace):
			}
			s.loopsStopped(forgetGrace)
		})
	}
	group.Wait()
}

// peerStanding is the other end before any frame: web or unix, another device
// or this host, and the pids holding it. A remote device has none to walk.
type peerStanding struct {
	web, remote bool
	// device names the peer on a close line, never by address. See daemon_closelog.go.
	device string
	// brokered is a channel the Treehouse broker opened. Only the broker link sets it.
	brokered bool
	pids     []int
	// seatUID is a peer running as the daemon's seat user. It is a seat wherever its
	// process sits, since a daemonized or entered process leaves the session tree.
	seatUID bool
}

// client is one connection's standing: which sessions it spawned, which it is
// attached to, and whether it may type.
type client struct {
	c    *conn
	link linkState
	peerStanding
	owned    map[string]bool
	attached map[string]*ptySession
	asks     []*askCall
	// asserted is a passkey assertion on this connection, which a remote device needs.
	asserted bool
	// passkeyAt is when a user-verified passkey assertion last finished on this connection.
	// Only an assertion sets it, never a resume, a device key or an enrollment. COI-6224.
	passkeyAt time.Time
	// held are the reads a locked device asked for, run once it unlocks. See hold.
	held []frame
	// lastUser is when a person last acted through this connection, and idleWatched is
	// whether the idle sweep has it. See daemon_idle.go.
	lastUser    atomic.Int64
	idleWatched bool
	// unlockNonce is the one a brokered channel's unlock token must carry, and
	// unlockFails counts the tokens refused on it.
	unlockNonce    string
	unlockFails    int
	ceremony       *passkeyCeremony
	deviceCeremony *deviceCeremony
	// resumeKey is the hash of the proof this connection holds, if resumeHeld.
	resumeKey  [sha256.Size]byte
	resumeHeld bool
	// connLogged counts the conn_log entries this connection wrote to the log.
	connLogged int
	// refused is the type and reason pairs this connection has logged. See logRefusal.
	refused map[string]bool
	// cancelsLogged counts the Escape and Ctrl-C lines this connection caused.
	cancelsLogged int
	// searchCancel stops this connection's transcript search still running (COI-3797).
	searchMu     sync.Mutex
	searchCancel context.CancelFunc
	// rosterSent is what a delta subscriber last received, nil for a full-roster one.
	rosterSent *rosterSent
}

func (d *daemon) serve(raw net.Conn) {
	pid, _ := peerPID(raw)
	uid, known := peerUID(raw)
	d.serveConn(newConn(raw), peerStanding{pids: []int{pid}, seatUID: d.seatUser != nil && known && uid == d.seatUser.uid})
}

func (d *daemon) serveConn(c *conn, peer peerStanding) {
	defer d.guard("connection")
	defer c.Close()
	opened := time.Now()
	var socket string
	var ended error
	if peer.web {
		defer func() { d.logClose(c, peer, socket, opened, ended) }()
	}
	hello, err := c.read()
	if err != nil {
		ended = err
		return
	}
	if hello.Type != "hello" {
		c.markCause("its first frame was not a hello")
		return
	}
	socket = hello.Socket
	if hello.Format != daemonFormat {
		c.markCause("it speaks format " + clip(hello.Format))
		_ = c.write(frame{Type: "welcome", Format: daemonFormat, DaemonID: d.daemonID(), Error: "unsupported format " + hello.Format})
		return
	}
	cl := &client{c: c, peerStanding: peer, owned: map[string]bool{}, attached: map[string]*ptySession{}}
	if !d.relink(cl, hello.Client, hello.Seq) {
		c.markCause("a newer dial of its page is already here")
		return
	}
	defer d.unlink(cl)
	welcome := frame{Type: "welcome", Format: daemonFormat, DaemonID: d.daemonID(), Node: d.node, Contained: d.contained, Version: version, PID: os.Getpid(), Features: []string{transcriptFeature, transcriptSearchFeature, transcriptSearchAllFeature, sendNewFeature, sendWaitFeature, sendIdleFeature, sendAlertFeature, sendInterruptFeature, sendOutcomeFeature, closeFeature, closeSelfFeature, holdFeature, statusFeature, meshStatusFeature, clearFeature, dropFeature, queueFeature, redirectFeature, contextFeature, claimFeature, typingGuardFeature, passkeyFeature, passkeyCheckFeature, approvalFeature, sessionsDeltaFeature, pingFeature, terminalsFeature, terminalLabelFeature, openURLFeature, artifactsFeature, artifactFocusFeature, mcpAppsFeature, inboxFeature, durableMailFeature, ptySizeFeature, deviceKeyFeature, githubTokenFeature, connLogFeature, githubWorkflowsFeature, askRelayFeature, askPendingFeature, stageFeature, composeFeature, inputIDFeature, stateAgeFeature, lastReplyFeature, activityFeature, backgroundFeature, closeUnpushedFeature, reopenFeature, dismissFeature, reloadFeature, originFeature, notifyFeature, hostKindFeature, hostKeepFeature, hostNameFeature, hostResolveFeature, pinsFeature, seatPinsFeature, notifyReplayFeature, notifyLogFeature, pageDismissalsFeature, notesFeature, noticesFeature, harnessFeature, placementFeature, loginFeature, sessionSizeFeature, timersFeature, watchesFeature, widgetsFeature, seatFilesFeature, pageReadFeature, draftStashFeature, pageViewsFeature, ackFeature, menusFeature, chartFeature, secretFormFeature, seatHintsFeature, autoResumeFeature, programStatusFeature, effortFeature, launchGateFeature, pushStatusFeature}, HostKind: string(d.hostKind()), Placement: d.placementPointer(), SeatLimit: d.seatLimit, SeatRoles: d.seatRoles}
	if d.hostKind() == hostDurable {
		welcome.Features = append(welcome.Features, pageStoreFeature, pageReplyFeature, typedPageFeature)
	}
	if d.pages != nil || !d.mesh.off {
		welcome.Features = append(welcome.Features, publishedReplyFeature)
	}
	if d.browserServed() {
		welcome.Features = append(welcome.Features, browserFeature, browserCloseFeature)
	}
	if d.users.PushEnabled() {
		welcome.Features = append(welcome.Features, pushFeature)
	}
	if !d.mesh.off {
		welcome.Features = append(welcome.Features, meshFeature, remoteEndFeature, meshRedirectFeature)
	}
	if d.imageRoot != "" {
		welcome.Features = append(welcome.Features, imageUploadFeature, imageThumbFeature, fileUploadFeature)
		welcome.FileMaxBytes, welcome.FileBudgetBytes = d.fileCap(), d.imageBudget
	}
	if d.mediaRoot != "" {
		welcome.Features = append(welcome.Features, mediaFeature, mediaFocusFeature)
	}
	if d.feedbackDir != "" {
		welcome.Features = append(welcome.Features, feedbackFeature)
	}
	if d.pages != nil {
		welcome.Features = append(welcome.Features, pagesFeature)
	}
	if d.users.ResumeEnabled() {
		welcome.Features = append(welcome.Features, resumeFeature)
	}
	if d.links != nil {
		welcome.Features, welcome.LinkPatterns = append(welcome.Features, linkResolveFeature), d.links.patterns
	}
	if d.linear != nil {
		welcome.Features = append(welcome.Features, d.linear.features()...)
	}
	if d.discord != nil {
		welcome.Features = append(welcome.Features, discordChannelsFeature)
	}
	if d.previews != nil {
		welcome.Features = append(welcome.Features, linkPreviewFeature)
	}
	if offer := d.users.Challenge(cl); offer != nil {
		welcome.Features, welcome.Unlock = append(welcome.Features, unlockTokenFeature), offer
	}
	// Only a loopback page shares this device, so only it hears the tailnet.
	if peer.web && !peer.remote {
		welcome.Features, welcome.Tailnet = append(welcome.Features, tailnetStateFeature), localTailnetState()
	}
	if peer.web {
		welcome.Typing = d.typingStanding(cl)
		welcome.DeviceKeyDomain = d.users.DeviceKeyDomain()
	}
	if err := c.write(welcome); err != nil {
		ended = err
		return
	}
	d.mu.Lock()
	d.conns++
	d.lastActive = time.Now()
	d.mu.Unlock()
	defer func() {
		cl.stopSearch()
		d.users.Disconnected(cl)
		for _, s := range cl.attached {
			s.detach(c)
		}
		d.hangUp(cl.asks)
		d.browsers.leave(c)
		d.feedback.dropOwner(cl)
		d.mu.Lock()
		d.conns--
		d.lastActive = time.Now()
		delete(d.subscribers, c)
		delete(d.idleClients, cl)
		delete(d.openers, c)
		delete(d.mediaWatchers, c)
		delete(d.menuWatchers, c)
		d.mu.Unlock()
		d.unwatchViews(c)
		d.pushSessions()
	}()
	run := func(message frame) {
		if err := d.handle(cl, message); err != nil {
			d.logRefusal(cl, message, reasonFor(err))
			_ = c.write(frame{Type: "error", ID: message.ID, ArtifactID: message.ArtifactID, Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err), RetryAfter: retryAfterFor(err)})
		}
	}
	for {
		message, err := c.read()
		if err != nil {
			ended = err
			return
		}
		if cl.link.replaced.Load() {
			return
		}
		if userFrame(message.Type) {
			cl.lastUser.Store(time.Now().UnixNano())
		}
		run(message)
		d.watchUnlock(cl)
		// Only this loop unlocks cl, so the frame just handled is the one that did.
		if len(cl.held) > 0 && d.users.Unlocked(cl) {
			held := cl.held
			cl.held = nil
			for _, message := range held {
				run(message)
			}
		}
	}
}

func (d *daemon) handle(cl *client, message frame) error {
	// Ahead of the typing guards, so a key they refuse is still seen to have arrived.
	if message.Type == "input" {
		d.noteCancelKey(cl, message.Session, message.Data)
	}
	if cl.remote && !d.users.Unlocked(cl) && d.lockedOut(message.Type) {
		cl.hold(message)
		return d.typingRefusal(cl, "")
	}
	if d.users.Handles(message.Type) {
		return d.users.Frame(cl, message)
	}
	switch message.Type {
	case "conn_log":
		return d.connLogFrame(cl, message)
	case "lock":
		return d.lockFrame(cl, message)
	case "spawn":
		var s *ptySession
		var err error
		switch message.Kind {
		case "":
			if message.Label != "" {
				return withExit(exitUsage, errors.New("a label belongs to a terminal spawn, and a seat is named by its role and identity"))
			}
			d.seatMu.Lock()
			if err = d.seatRoom(message.Role); err == nil {
				s, err = d.spawn(message)
			}
			d.seatMu.Unlock()
		case kindTerminal:
			// A shell on this host is what COI-2488 gates for a remote device.
			age, fresh := d.users.ProofAge(cl)
			if cl.remote && !fresh {
				return withReason(reasonRemoteTerminal, errors.New("a remote device cannot open a terminal here yet"))
			}
			s, err = d.spawnTerminal(message)
			if err == nil && cl.remote {
				d.auditRemoteTerminal(cl, message, s, age)
			}
		default:
			err = withExit(exitUsage, fmt.Errorf("no spawn kind named %q", message.Kind))
		}
		if err != nil {
			return err
		}
		cl.owned[s.name] = true
		cl.attached[s.name] = s
		// The reply goes first, since a client reads up to it and no further.
		// The replay then carries whatever the child printed in between.
		if err := cl.c.write(frame{Type: "spawned", ID: message.ID, Session: s.name, PID: s.pid, Kind: s.kind, Label: s.label}); err != nil {
			return err
		}
		d.attachLogged(cl, s, true, 0)
		d.pushSessions()
		return nil
	case "attach":
		s := d.attachable(message.Session)
		if s == nil {
			if earlier, ok := d.endedCode(message.Session); ok {
				return cl.c.write(frame{Type: "exited", ID: message.ID, Session: message.Session, Code: earlier.code, EndedBy: earlier.by})
			}
			return withExit(exitOffRoster, fmt.Errorf("no live session named %q", message.Session))
		}
		cl.attached[s.name] = s
		if err := cl.c.write(frame{Type: "attached", ID: message.ID, Session: s.name, PID: s.pid}); err != nil {
			return err
		}
		if d.mayResize(cl) {
			s.report(cl.c, message.Rows, message.Cols, &message.Scales)
		}
		if size, ok := s.sizeFrame(); ok {
			if err := cl.c.write(size); err != nil {
				return err
			}
		}
		d.attachLogged(cl, s, message.Replay, message.Offset)
		d.pushSessions()
		return nil
	case "detach":
		if s := cl.attached[message.Session]; s != nil {
			s.detach(cl.c)
			delete(cl.attached, message.Session)
			d.pushSessions()
		}
		return nil
	case "input":
		s := cl.attached[message.Session]
		if s == nil {
			return fmt.Errorf("not attached to %q", message.Session)
		}
		if !cl.owned[s.name] {
			if err := d.typingRefusal(cl, "a process inside a treehouse session cannot type into one, use `treectl send`"); err != nil {
				return err
			}
		}
		d.notePerson(cl)
		if message.InputID != "" {
			repeat, err := d.claimInput(s.name, message.InputID, message.Data)
			if repeat || err != nil {
				return err
			}
			s.touch(cl.c)
			if err := s.typeInput(message.Data); err != nil {
				d.releaseInput(message.InputID)
				return err
			}
			return nil
		}
		s.touch(cl.c)
		return s.typeInput(message.Data)
	case "focus":
		// A client says a person is looking at this seat, so under latest its box counts.
		if s := cl.attached[message.Session]; s != nil && d.mayResize(cl) {
			d.notePerson(cl)
			s.touch(cl.c)
		}
		return nil
	case "image_upload":
		return d.uploadImage(cl, message)
	case "file_upload":
		return d.uploadFile(cl, message)
	case "image_thumb":
		return d.imageThumb(cl, message)
	case "feedback_image":
		return d.feedbackImage(cl, message)
	case "feedback":
		return d.saveFeedback(cl, message)
	case "open_url":
		return d.openURL(cl, message)
	case "artifact_add":
		return d.artifactAdd(cl, message)
	case "artifact_waiting", "artifact_remove":
		return d.artifactChange(cl, message)
	case "artifact_focus":
		return d.artifactFocus(cl, message)
	case "page_publish":
		return d.pagePublish(cl, message)
	case "page_list", "page_remove":
		return d.pageCall(cl, message)
	case "page_unshare":
		return d.pageUnshare(cl, message)
	case "page_pin", "page_unpin":
		return d.pagePin(cl, message)
	case "page_view":
		return d.pageViewed(cl, message)
	case "page_views_get":
		return d.pageViewsGet(cl, message)
	case "page_host":
		return d.pageHost(cl, message)
	case "page_ask":
		return d.pageAsk(cl, message)
	case "page_typed":
		return d.pageTyped(cl, message)
	case "page_store_read", "page_store_write":
		return d.pageStoreSeat(cl, message)
	case "page_store_get":
		return d.pageStoreGet(cl, message)
	case "page_store_put":
		return d.pageStorePut(cl, message)
	case "page_reply":
		return d.pageReply(cl, message)
	case "page_find":
		return d.pageFind(cl, message)
	case "push_status":
		return d.pushStatusFrame(cl, message)
	case "push_test":
		return d.pushTestFrame(cl, message)
	case "resize":
		if s := cl.attached[message.Session]; s != nil && d.mayResize(cl) {
			s.report(cl.c, message.Rows, message.Cols, nil)
		}
		return nil
	case "send":
		return d.send(cl.c, message)
	case "auto_resume":
		return d.autoResumeFrame(cl, message)
	case "compose":
		return d.compose(cl, message)
	case "draft_stash":
		return d.draftStashFrame(cl, message)
	case "drafts", "draft_restore", "draft_discard", "draft_seen":
		return d.draftsFrame(cl, message)
	case "close":
		return d.closeSession(cl, message)
	case "stage":
		return d.stage(cl, message)
	case "status":
		if shell, err := d.readableTerminal(message); err != nil || shell != nil {
			if err != nil {
				return err
			}
			shell.readScreen()
			status := shell.statusAs(message.Lines, redactScreen)
			status.Drafted = status.Drafted || shell.draftHeld()
			return cl.c.write(frame{Type: "status", ID: message.ID, Session: shell.name, Status: &status})
		}
		name, host, addressed := strings.Cut(message.Target, "@")
		if addressed {
			if name == "" || host == "" {
				return withExit(exitUsage, fmt.Errorf("%q should read name@host", message.Target))
			}
			if !d.isSelfHost(host) {
				go d.statusRemote(cl.c, message, name, host)
				return nil
			}
			message.Target = name
		}
		s, err := d.oneNamed(message.Target, addressed)
		if err != nil {
			if linked := d.mesh.hostNames(); exitCodeFor(err) == exitOffRoster && linked != "none" {
				return withExit(exitOffRoster, fmt.Errorf("%w. `name@host` reads a seat on a linked host (%s)", err, linked))
			}
			return err
		}
		status := s.status(message.Lines)
		status.Awake = d.awake.state()
		return cl.c.write(frame{Type: "status", ID: message.ID, Session: s.name, Status: &status})
	case "seat_files":
		return d.seatFiles(cl, message)
	case "seat_file":
		return d.seatFileRead(cl, message)
	case "transcript":
		return d.transcript(cl, message)
	case "link_resolve":
		return d.resolveLinks(cl, message)
	case "linear_list", "linear_record", "linear_comment", "linear_status":
		return d.linearFrame(cl, message)
	case "discord_channels":
		return d.discordChannels(cl, message)
	case "seat_hints":
		return d.seatHints(cl, message)
	case "link_preview":
		return d.previewLink(cl, message)
	case "transcript_search":
		return d.startSearch(cl, message)
	case "last_reply":
		s, err := d.oneTarget(message.Target)
		if err != nil {
			return err
		}
		view := s.lastReplyView()
		return cl.c.write(frame{Type: "last_reply", ID: message.ID, Session: s.name, Reply: &view})
	case "clear":
		return d.clearSession(cl, message)
	case "effort":
		return d.effortSession(cl, message)
	case "drop":
		return d.dropSession(cl, message)
	case "queue":
		return d.queueSession(cl, message)
	case "redirect":
		return d.redirectSession(cl, message)
	case "widget_save", "widget_data", "widget_list", "widget_remove":
		return d.widgetFrame(cl, message)
	case "timer_add":
		return d.addTimer(cl, message)
	case "timer_list":
		return d.listTimers(cl, message)
	case "timer_cancel":
		return d.cancelTimer(cl, message)
	case "watch_add":
		return d.addWatch(cl, message)
	case "watch_list":
		return d.listWatches(cl, message)
	case "watch_cancel":
		return d.cancelWatch(cl, message)
	case "activity":
		return d.activity(cl, message)
	case sessionSizeFrame:
		return d.sessionSize(cl, message)
	case "inbox":
		// Only the token names whose inbox it is, never a target.
		s := d.byToken(message.Token)
		if s == nil {
			return withExit(exitUsage, errors.New("the token names no live session, and an inbox belongs to one"))
		}
		return cl.c.write(frame{Type: "inbox", ID: message.ID, Session: s.name, Inbox: s.inbox.take(message.All)})
	case "claim":
		name, err := d.claimName(message.Session, message.Peek)
		if err != nil {
			return err
		}
		return cl.c.write(frame{Type: "claimed", ID: message.ID, Session: name})
	case "launch_check":
		return d.launchCheck(cl.c, message)
	case "ping":
		// A cheap probe: frames on one connection are handled in order, so a pong proves the
		// input before it landed, as list does without the roster (COI-3992).
		return cl.c.write(frame{Type: "pong", ID: message.ID})
	case "list":
		views := d.views()
		d.attachPinned(views)
		d.noteSeen(d.callerSession(cl, message.Token), views)
		reply := frame{Type: "sessions", ID: message.ID, Sessions: views, Terminals: d.terminalViews(), Dead: d.deadList(), SeatLimit: d.seatLimit, SeatRoles: d.seatRoles}
		if message.Mesh {
			reply.Remote = d.remoteSeats()
			d.noteSeenRemote(d.callerSession(cl, message.Token), reply.Remote)
		}
		return cl.c.write(reply)
	case "launch":
		if cl.web {
			if err := d.typingRefusal(cl, "a process inside a treehouse session cannot launch a seat as the operator, use `treectl send --launch`"); err != nil {
				return err
			}
		}
		if !safeRoleSlug(message.Role) || (message.Seat != "" && !isNativeHarness(message.Seat)) {
			return withExit(exitUsage, fmt.Errorf("launch needs a role slug and, optionally, a native seat"))
		}
		if err := d.seatRoom(message.Role); err != nil {
			return err
		}
		if err := d.launch(message.Role, message.Seat); err != nil {
			return withExit(exitSpawn, err)
		}
		return cl.c.write(frame{Type: "launched", ID: message.ID, Role: message.Role, Seat: message.Seat})
	case "reopen":
		return d.reopenSession(cl, message)
	case "dismiss":
		return d.dismissSeat(cl, message)
	case "dismiss_notice":
		return d.dismissNotice(cl, message)
	case "reload":
		return d.reloadSession(cl, message)
	case "notify":
		return d.notify(cl, message)
	case "send_note":
		return d.sendNote(cl, message)
	case "note_dismiss":
		return d.noteDismissFrame(cl, message)
	case "login_start":
		return d.loginStart(cl, message)
	case "logins":
		return d.writeLogins(cl, message.ID)
	case "login_code", "login_cancel":
		return d.loginAnswer(cl, message)
	case "roster":
		roster, err := d.roster(context.Background())
		if err != nil {
			return err
		}
		return cl.c.write(frame{Type: "roster", ID: message.ID, Roster: &roster})
	case "hosts":
		return d.hosts(cl.c, message)
	case "host_kind":
		return d.hostKindFrame(cl, message)
	case "host_keep":
		return cl.c.write(frame{Type: "host_keep", ID: message.ID, Kept: d.keeper.report()})
	case "host_name":
		return d.hostNameFrame(cl, message)
	case "host_resolve":
		return d.hostRouteFrame(cl, message)
	case "pin", "pins_merge":
		return d.pinFrame(cl, message)
	case "seat_pins", "seat_pin":
		return d.seatPinFrame(cl, message)
	case "notice_seen":
		return d.noticeSeenFrame(cl, message)
	case "notify_log":
		return d.notifyLogFrame(cl, message)
	case "page_dismiss", "page_dismissals_merge":
		return d.dismissalFrame(cl, message)
	case "github_token":
		return d.githubToken(cl, message)
	case "whoami":
		s := d.byToken(message.Token)
		if s == nil {
			return withExit(exitUsage, errors.New("the token names no live session"))
		}
		return cl.c.write(frame{Type: "sessions", ID: message.ID, Sessions: []sessionView{s.view()}})
	case "subscribe":
		if message.Channel == "views" {
			return d.watchViews(cl, message)
		}
		if message.Channel == "open_url" {
			return d.watchOpens(cl, message)
		}
		if message.Channel == "media" {
			return d.watchMedia(cl, message)
		}
		if message.Channel == "menus" {
			return d.watchMenus(cl, message)
		}
		if message.Channel != "sessions" {
			return fmt.Errorf("no channel named %q", message.Channel)
		}
		// Under pushMu, so no push lands between the first roster and the record of it.
		d.pushMu.Lock()
		views, terminals, dead := d.views(), d.terminalViews(), d.deadList()
		if message.Delta {
			cl.remember(views, terminals, dead)
		}
		d.noticeMu.Lock()
		d.mu.Lock()
		d.subscribers[cl.c] = cl
		d.mu.Unlock()
		missed := d.notifyLog.unseen()
		d.noticeMu.Unlock()
		err := cl.c.write(frame{Type: "sessions", ID: message.ID, Channel: "sessions", Sessions: views, Terminals: terminals, Dead: dead})
		d.pushMu.Unlock()
		if err != nil {
			return err
		}
		pins := d.pins.snapshot()
		if err := cl.c.write(frame{Type: "pins", Pins: &pins}); err != nil {
			return err
		}
		if err := d.replayNotices(cl, missed); err != nil {
			return err
		}
		if err := d.replayWidgets(cl.c); err != nil {
			return err
		}
		dismissals := d.dismissals.snapshot()
		if err := cl.c.write(frame{Type: "page_dismissals", Dismissals: &dismissals}); err != nil {
			return err
		}
		notes := d.notes.snapshot()
		if err := cl.c.write(frame{Type: "notes", Notes: &notes}); err != nil {
			return err
		}
		for _, ask := range d.pendingAsks() {
			if err := cl.c.write(frame{Type: "ask", Ask: &ask}); err != nil {
				return err
			}
		}
		for _, ask := range d.secrets.list() {
			if err := cl.c.write(frame{Type: "secret_ask", SecretAsk: &ask}); err != nil {
				return err
			}
		}
		if waiting := d.users.PendingApprovals(); cl.web && len(waiting) > 0 {
			return cl.c.write(frame{Type: "approvals", Approvals: waiting})
		}
		return nil
	case "media_show":
		return d.showMedia(cl, message)
	case "chart_show":
		return d.showChart(cl, message)
	case "media_read":
		return d.readMedia(cl, message)
	case "media_focus":
		return d.focusMedia(cl, message)
	case "browser_watch":
		return d.browserWatch(cl, message)
	case "browser_unwatch":
		return d.browserUnwatch(cl, message)
	case "browser_control":
		return d.browserControl(cl, message)
	case "browser_input", "browser_navigate":
		return d.browserDrive(cl, message)
	case "browser_close":
		return d.browserClose(cl, message)
	case "gateway_add":
		return d.addGateway(cl, message)
	case "view_call":
		return d.viewCall(cl, message)
	case "view_close":
		return d.closeView(cl, message)
	case "secret_ask":
		return d.secretAskFrame(cl, message)
	case "secret_answer", "secret_cancel":
		return d.secretAnswer(cl, message)
	case "ask":
		return d.ask(cl, message)
	case "answer":
		return d.answer(cl, message)
	case "menu_answer":
		return d.menuAnswer(cl, message)
	case "menu_preview":
		return d.menuPreview(cl, message)
	case "menu_cancel":
		return d.menuCancel(cl, message)
	case "grant_request":
		return d.grantRequest(cl, message)
	case "grant_check":
		return d.grantCheck(cl, message)
	case "withdraw_ask":
		return d.withdraw(cl, message)
	case "cancel_ask":
		if !d.settle(message.AskID, choiceAnswer{State: "cancelled", Reason: dismissedReason}) {
			return withExit(exitOffRoster, fmt.Errorf("no pending ask %q", message.AskID))
		}
		return cl.c.write(frame{Type: "asked", ID: message.ID, AskID: message.AskID, State: "cancelled"})
	}
	return fmt.Errorf("unknown frame type %q", message.Type)
}

func (d *daemon) session(name string) *ptySession {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.sessions[name]
}

func (d *daemon) byToken(token string) *ptySession {
	if token == "" {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tokens[token]
}

func (d *daemon) views() []sessionView {
	d.mu.Lock()
	sessions := make([]*ptySession, 0, len(d.sessions))
	for _, s := range d.sessions {
		sessions = append(sessions, s)
	}
	d.mu.Unlock()
	views := make([]sessionView, 0, len(sessions))
	for _, s := range sessions {
		views = append(views, s.view())
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Name < views[j].Name })
	d.attachTimers(views)
	return views
}

// spawn refuses a name a live session holds rather than ending it, since two
// sessions of one role run side by side. The name is who answers, not a harness.
func (d *daemon) spawn(message frame) (*ptySession, error) {
	if len(message.Argv) == 0 {
		return nil, withExit(exitUsage, errors.New("spawn needs an argv"))
	}
	name := strings.TrimSpace(message.Session)
	if name == "" {
		name = "session-" + randomID(3)
	}
	if earlier := d.session(name); earlier != nil {
		return nil, withExit(exitUsage, fmt.Errorf(
			"session %s is already running as pid %d, so this launch would take its name", name, earlier.pid))
	}
	// Read before the spawn, whose record may replace the predecessor's.
	brief := d.restartBrief(message, time.Now())
	s, err := startPTYSession(d, name, message)
	if err != nil {
		return nil, err
	}
	// Queued before the name is reachable, so it is the seat's first input.
	if brief != "" {
		tellSender(s, brief)
	}
	d.mu.Lock()
	d.sessions[name] = s
	d.tokens[s.token] = s
	d.awake.nudge()
	delete(d.claims, name)
	// A fresh instance answers one new-instance send, so two asked for at once
	// open two sessions rather than both landing in the first.
	var adopted []*pendingSend
	tookFresh := false
	kept := d.orphans[:0]
	for _, orphan := range d.orphans {
		if orphan.target == s.role && (!orphan.fresh || !tookFresh) {
			tookFresh = tookFresh || orphan.fresh
			adopted = append(adopted, orphan)
			continue
		}
		kept = append(kept, orphan)
	}
	d.orphans = kept
	d.lastActive = time.Now()
	d.mu.Unlock()
	for _, orphan := range adopted {
		if orphan.fresh && orphan.sender != nil {
			s.mu.Lock()
			s.launcher = orphan.sender.name
			s.mu.Unlock()
		}
		orphan.launched = true
		d.noteSeenOne(orphan.sender, s)
		s.enqueue(orphan)
	}
	if len(adopted) > 0 {
		d.saveOrphans()
	}
	if s.role == feedbackRole {
		go func() {
			defer d.guard("feedback hand-off")
			d.handWaitingFeedback()
		}()
	}
	d.logf("spawned %s as pid %d: %s", name, s.pid, strings.Join(message.Argv, " "))
	d.recordSession(s, message)
	s.watch()
	d.reconcileCanonicalPins()
	return s, nil
}

// claimHold is how long a granted pool name waits for its spawn. A launch that
// dies first frees the name when this lapses.
const claimHold = 2 * time.Minute

// claimName grants the first free name of base, base-2, base-3, free meaning no live
// session and no unexpired grant. See docs/aterm-daemon.md.
func (d *daemon) claimName(base string, peek bool) (string, error) {
	if base == "" || slugify(base) != base {
		return "", withExit(exitUsage, errors.New("claim needs a slugged session name"))
	}
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	for name, until := range d.claims {
		if !now.Before(until) {
			delete(d.claims, name)
		}
	}
	name := poolName(base, func(candidate string) bool {
		_, live := d.sessions[candidate]
		_, shell := d.terminals[candidate]
		_, held := d.claims[candidate]
		// The bare name is the role's stable name and stays reusable. Pool slots retire.
		return live || shell || held || (candidate != base && d.retiredName(candidate, now))
	})
	if !peek {
		d.claims[name] = now.Add(claimHold)
	}
	return name, nil
}

// endedMemory is how long a finished session's exit code stays answerable.
const endedMemory = 10 * time.Minute

type endedSession struct {
	code int
	by   string
	at   time.Time
}

func (d *daemon) endedCode(name string) (endedSession, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	earlier, ok := d.ended[name]
	return earlier, ok && time.Since(earlier.at) <= endedMemory
}

// recordSession writes the session's ledger record, logging a failure. A child
// that already exited gets its end stamp here, since markEnded ran first.
func (d *daemon) recordSession(s *ptySession, message frame) {
	s.mu.Lock()
	s.conversation = harnessConversation(message.Seat, message.Argv)
	s.mu.Unlock()
	if d.ledgerDir == "" {
		return
	}
	d.ledgerMu.Lock()
	defer d.ledgerMu.Unlock()
	entry := ledgerEntry{
		Name: s.name, Role: s.role, Identity: s.identity, Seat: s.seat,
		Cwd: message.Cwd, Argv: message.Argv, Conversation: harnessConversation(message.Seat, message.Argv), Home: homeOf(message.Env), Dirs: harnessDirsOf(message.Env), Started: s.started.UTC(),
	}
	select {
	case <-s.done:
		s.mu.Lock()
		now, code := time.Now().UTC(), s.exitCode
		s.mu.Unlock()
		entry.Ended, entry.Code = &now, &code
	default:
	}
	if err := writeLedger(d.ledgerDir, entry); err != nil {
		d.logf("could not record %s for resume: %v", s.name, err)
	}
}

// markEnded stamps the exit onto a session's record, which stays resumable.
func (d *daemon) markEnded(s *ptySession) {
	if d.ledgerDir == "" {
		return
	}
	d.ledgerMu.Lock()
	lost := s.endReason() == endedByLost
	for _, entry := range readLedger(d.ledgerDir) {
		// A pool name recurs, so the record under it may already be a newer session's.
		if entry.Name != s.name || !entry.Started.Equal(s.started) {
			continue
		}
		s.mu.Lock()
		now, code := time.Now().UTC(), s.exitCode
		s.mu.Unlock()
		entry.Ended, entry.Code = &now, &code
		entry.Lost = lost
		if err := writeLedger(d.ledgerDir, entry); err != nil {
			d.logf("could not mark %s ended: %v", s.name, err)
		}
	}
	d.ledgerMu.Unlock()
	if lost {
		d.refreshDead()
	}
}

// forget drops an ended session, unless a newer one already took its name.
func (d *daemon) forget(s *ptySession) {
	if s.kind == kindTerminal {
		d.forgetTerminal(s)
		return
	}
	by := s.endReason()
	d.mu.Lock()
	if d.sessions[s.name] == s {
		delete(d.sessions, s.name)
		d.searching.drop(s.name)
		d.awake.nudge()
	}
	delete(d.tokens, s.token)
	d.lastActive = time.Now()
	d.ended[s.name] = endedSession{code: s.exitCode, by: by, at: time.Now()}
	d.retire(s.name, time.Now())
	delete(d.seen, s.name)
	defer d.markEnded(s)
	for name, earlier := range d.ended {
		if time.Since(earlier.at) > endedMemory {
			delete(d.ended, name)
		}
	}
	d.mu.Unlock()
	// A reload brings the same conversation back, so its questions wait for it.
	if by != endedByReload {
		d.settleWhere(func(ask choiceAsk) bool { return ask.Session == s.name }, s.name+" ended")
	}
	d.rehomeAsks(s.name)
	d.browsers.end(s.name)
	d.dropApps(s.name)
	s.dropImages(d.imageRoot)
	d.dropMedia(s)
	d.endArtifacts(s)
	d.endWidgets(s)
	if d.finishShadow != nil && s.pid > 0 {
		d.finishShadow(s.pid)
	}
	d.pushSessions()
	d.reconcileCanonicalPins(s)
}

// send resolves the sender from its token and never from anything it says.
func (d *daemon) send(c *conn, message frame) error {
	sender := d.byToken(message.Token)
	if sender == nil {
		return withExit(exitUsage, errors.New(
			"treectl send speaks for a session treehouse launched, and this token names no live one"))
	}
	if strings.TrimSpace(message.Body) == "" {
		return withExit(exitUsage, errors.New("the message is empty"))
	}
	if len(message.Body) > maxSendBody {
		return errSendTooLong()
	}
	if message.Interrupt && (message.New || message.Launch || strings.Contains(message.Target, "@")) {
		return withExit(exitUsage, errors.New("--interrupt stops a live seat on this host, so it takes no --new, --launch or name@host"))
	}
	if name, ref := splitRef(message.Target); ref != "" {
		if live := d.session(name); live != nil {
			if sessionRef(live.name, live.started) != ref {
				return withExit(exitUsage, fmt.Errorf("%s@%s is not a session. `treectl agents` shows its ref", name, ref))
			}
			message.Target = name
			return d.sendLocal(c, message, sender)
		}
	}
	if !message.New && !message.Launch && !strings.Contains(message.Target, "@") {
		message.Target = d.coordinatorTarget(message.Target, sender)
	}
	if name, host, addressed := strings.Cut(message.Target, "@"); addressed {
		if name == "" || host == "" {
			return withExit(exitUsage, fmt.Errorf("%q should read name@host", message.Target))
		}
		if !d.isSelfHost(host) {
			return d.sendRemote(c, message, sender, name, host)
		}
		message.Target = name
	} else if (message.New || message.Launch) && safeRoleSlug(message.Target) {
		if placed, err := d.sendPlaced(c, message, sender); placed || err != nil {
			return err
		}
	} else if err := d.refuseSharedName(message); err != nil {
		return err
	}
	return d.sendLocal(c, message, sender)
}

// sendLocal is a send whose seat is on this host.
func (d *daemon) sendLocal(c *conn, message frame, sender *ptySession) error {
	from := sender.role + " " + sender.identity
	pending := &pendingSend{
		msg: peerMessage{
			ID:       randomID(6),
			From:     from,
			Target:   message.Target,
			Accepted: time.Now().UTC(),
			Urgent:   message.Urgent,
			Deadline: message.Deadline,
		},
		text:       envelope(sender.role, sender.identity, message.Body),
		replyTo:    sender.identity,
		done:       make(chan struct{}),
		d:          d,
		sender:     sender,
		notifyIdle: message.NotifyIdle,
	}
	pending.shown, pending.cut = bodyHead(message.Body)
	if message.New {
		if !safeRoleSlug(message.Target) || d.session(message.Target) != nil {
			return withExit(exitUsage, fmt.Errorf("new opens an instance of a role, and %q is not a role slug", message.Target))
		}
		if err := crossRoleRefusal(sender, message.Target); err != nil {
			return err
		}
		pending.target, pending.fresh = message.Target, true
		pending.setState("launching", "a new instance was asked to open")
		d.mu.Lock()
		d.orphans = append(d.orphans, pending)
		d.mu.Unlock()
		d.saveOrphans()
		go d.reportSent(c, message.ID, pending, message.Wait)
		return nil
	}
	targets := d.resolve(message.Target)
	if slices.Contains(targets, sender) {
		return withExit(exitUsage, fmt.Errorf("%s is this session", message.Target))
	}
	if message.Interrupt && len(targets) == 0 {
		return withExit(exitOffRoster, fmt.Errorf("no live session answers to %q. Live: %s", message.Target, d.liveNames()))
	}
	switch {
	case len(targets) > 1:
		names := make([]string, 0, len(targets))
		for _, target := range targets {
			names = append(names, target.name)
		}
		return withExit(exitUsage, fmt.Errorf("%q matches %s, name one", message.Target, strings.Join(names, ", ")))
	case len(targets) == 1 && message.Effort != "":
		return withExit(exitUsage, fmt.Errorf("%s is live, so --effort has no seat to open. `treectl effort %s <level>` sets it", targets[0].name, targets[0].name))
	case len(targets) == 1:
		if message.Interrupt {
			if err := d.interruptSeat(sender, targets[0]); err != nil {
				return err
			}
		}
		d.noteSeenOne(sender, targets[0])
		targets[0].enqueue(pending)
		d.clearAcks(targets[0], "", sender.role, sender.identity)
		if within := ackWithin(message.Ack); within > 0 {
			d.trackAck(sender, pending.msg.ID, targets[0].name, "", targets[0].role, targets[0].identity, within, pending.stateLine)
		}
	case message.Launch && safeRoleSlug(message.Target):
		if err := crossRoleRefusal(sender, message.Target); err != nil {
			return err
		}
		pending.target = message.Target
		pending.setState("launching", "no live session, one was asked to open")
		d.mu.Lock()
		d.orphans = append(d.orphans, pending)
		d.mu.Unlock()
		d.saveOrphans()
	default:
		hosts := ""
		if !message.Launch && !message.New {
			name, host, err := d.remoteTarget(message.Target)
			switch {
			case err == nil:
				message.Target = name
				return d.sendRemote(c, message, sender, name, host)
			case !errors.Is(err, errMeshTargetNotFound):
				return err
			}
			if linked := d.mesh.hostNames(); linked != "none" {
				hosts = ", and none on a linked host (" + linked + ")"
			}
		}
		return withExit(exitOffRoster, fmt.Errorf("no live session answers to %q. Live: %s%s",
			message.Target, d.liveNames(), hosts))
	}
	go d.reportSent(c, message.ID, pending, message.Wait)
	return nil
}

// reportSent waits 3s, or as long as the sender asked, for a final state. A launching
// message answers at once. One not final by then owes its sender a receipt.
func (d *daemon) reportSent(c *conn, id string, pending *pendingSend, wait int) {
	defer d.guard("send report")
	limit := 3 * time.Second
	if wait > 0 {
		limit = min(time.Duration(wait)*time.Second, maxSendWait)
	}
	if pending.snapshot().State != "launching" {
		select {
		case <-pending.done:
		case <-time.After(limit):
		}
	}
	snapshot := pending.snapshot()
	_ = c.write(frame{Type: "sent", ID: id, Message: &snapshot})
	if !finalState(snapshot.State) {
		pending.armReceipt()
	}
}

// forgetGrace is how long a close waits for the daemon to drop an ended session's name.
const forgetGrace = 5 * time.Second

// closeSession ends a live session and drops it, which closing its window does
// not. It never ends the caller or a session the caller runs inside.
func (d *daemon) closeSession(cl *client, message frame) error {
	if message.Self {
		return d.closeSelf(cl, message)
	}
	_, onHost := splitHost(message.Target)
	if relayed, err := d.relayEnd(cl, &message, meshClose); relayed || err != nil {
		return err
	}
	if shell := d.terminal(message.Target); shell != nil {
		return d.closeTerminal(cl, message, shell)
	}
	target, ref, qualified := d.localTarget(message.Target)
	s, err := d.oneNamed(target, onHost != "" || qualified)
	if err != nil {
		return err
	}
	caller := d.byToken(message.Token)
	if caller == s {
		return withExit(exitUsage, fmt.Errorf("%s is this session", s.name))
	}
	if err := d.staleTarget(caller, ref, s); err != nil {
		return err
	}
	if d.clientDescendsFrom(cl, map[int]bool{s.pid: true}) {
		return withExit(exitUsage, fmt.Errorf("this caller runs inside %s, so closing it would end the caller too", s.name))
	}
	by := "a client outside every session"
	if caller != nil {
		by = caller.name
	}
	left := d.timersLeft(s)
	code, err := d.endSession(s, message.Force, by)
	if err != nil {
		return err
	}
	return cl.c.write(frame{Type: "closed", ID: message.ID, Session: s.name, Code: code, Text: left})
}

// endSession closes s for by under every close hold, and reports its exit code.
func (d *daemon) endSession(s *ptySession, force bool, by string) (int, error) {
	if err := closeHeld(s); err != nil {
		return 0, err
	}
	if err := closeUnpushed(s, force); err != nil {
		return 0, err
	}
	d.logf("closing session %s (pid %d) for %s", s.name, s.pid, by)
	if err := endUnlessHeld(s, endedByClose); err != nil {
		return 0, err
	}
	select {
	case <-s.done:
	default:
		return 0, fmt.Errorf("%s (pid %d) did not end after SIGKILL", s.name, s.pid)
	}
	select {
	case <-s.forgotten:
	case <-time.After(forgetGrace):
		return 0, fmt.Errorf("%s ended but the daemon still holds its name", s.name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitCode, nil
}

// clearRoles may clear another seat. Kai's own client always may, and clearing
// discards a seat's context, so no other role does.
var clearRoles = map[string]bool{"prod-director": true}

// clearSession types a harness's clear command into an idle session, for Kai or
// the director. See docs/aterm-daemon.md.
func (d *daemon) clearSession(cl *client, message frame) error {
	if cl.remote {
		if err := d.typingRefusal(cl, ""); err != nil {
			return err
		}
	}
	target, ref, qualified := d.localTarget(message.Target)
	s, err := d.oneNamed(target, qualified)
	if err != nil {
		return err
	}
	caller := d.byToken(message.Token)
	switch {
	case caller != nil && !clearRoles[caller.role]:
		return withExit(exitUsage, fmt.Errorf("the %s role may not clear a session, only the operator and the director do", caller.role))
	case caller == nil && d.clientDescendsFrom(cl, d.sessionRoots()):
		return withExit(exitUsage, errors.New("a process inside a session must present its session token to clear another"))
	case caller == s:
		return withExit(exitUsage, fmt.Errorf("%s is this session, and clearing it would discard the context doing the clearing", s.name))
	}
	if err := d.staleTarget(caller, ref, s); err != nil {
		return err
	}
	command, known := clearCommandOf(s.seat)
	if !known {
		return withExit(exitUsage, fmt.Errorf("%s runs the %s harness, which has no clear command treehouse knows", s.name, s.seat))
	}
	view := s.view()
	held := s.operatorHold(time.Now())
	s.mu.Lock()
	touched := s.boxTouched()
	s.mu.Unlock()
	switch {
	case view.State == statePrompt:
		return withExit(exitUsage, fmt.Errorf("%s sits on a prompt, and the command would answer it", s.name))
	case held != "":
		return withExit(exitUsage, fmt.Errorf("%s holds %s, and the clear command would submit it, so it stays, and --force does not override that", s.name, held))
	case touched:
		return withExit(exitUsage, fmt.Errorf("%s has spaces or blank lines in its box, which the clear command would be typed after, so it stays", s.name))
	case !message.Force && view.Pending > 0:
		return withExit(exitUsage, fmt.Errorf("%s holds undelivered messages, so it stays unless forced", s.name))
	case !message.Force && view.State != stateIdle:
		return withExit(exitUsage, fmt.Errorf("%s is %s, so it stays unless forced", s.name, view.State))
	}
	by := "the operator's client"
	if caller != nil {
		by = caller.name
	}
	d.logf("clearing session %s (%s) for %s", s.name, command, by)
	if err := s.typeCommand(command); err != nil {
		return err
	}
	return cl.c.write(frame{Type: "cleared", ID: message.ID, Session: s.name, Text: command})
}

// oneTarget resolves a target to exactly one live session, or says why not.
func (d *daemon) oneTarget(target string) (*ptySession, error) {
	targets := d.resolve(target)
	switch {
	case len(targets) == 0:
		return nil, withExit(exitOffRoster, fmt.Errorf("no live session answers to %q. Live: %s", target, d.liveNames()))
	case len(targets) > 1:
		names := make([]string, 0, len(targets))
		for _, match := range targets {
			names = append(names, match.name)
		}
		return nil, withExit(exitUsage, fmt.Errorf("%q matches %s, name one", target, strings.Join(names, ", ")))
	}
	return targets[0], nil
}

func (d *daemon) liveNames() string {
	views := d.views()
	if len(views) == 0 {
		return "none"
	}
	names := make([]string, 0, len(views))
	for _, view := range views {
		names = append(names, view.Name)
	}
	return strings.Join(names, ", ")
}

// resolve takes the first tier that matches anything: the session name, then
// the role, then the identity, then the harness.
func (d *daemon) resolve(target string) []*ptySession {
	target = strings.TrimSpace(target)
	d.mu.Lock()
	defer d.mu.Unlock()
	tiers := []func(*ptySession) bool{
		func(s *ptySession) bool { return s.name == target },
		func(s *ptySession) bool { return s.role == target },
		func(s *ptySession) bool { return slugify(s.identity) == slugify(target) && slugify(target) != "" },
		// A stamp reads "role Identity", and a goose seat answers with those words (COI-2822).
		func(s *ptySession) bool { return s.name == slugify(target) && slugify(target) != "" },
		func(s *ptySession) bool { return s.seat == target },
	}
	for _, match := range tiers {
		var found []*ptySession
		for _, s := range d.sessions {
			if match(s) {
				found = append(found, s)
			}
		}
		if len(found) > 0 {
			sort.Slice(found, func(i, j int) bool { return found[i].name < found[j].name })
			return found
		}
	}
	return nil
}

func (d *daemon) expireOrphans(now time.Time) {
	d.mu.Lock()
	var expired []*pendingSend
	kept := d.orphans[:0]
	for _, orphan := range d.orphans {
		if now.Sub(orphan.msg.Accepted) > launchWait {
			expired = append(expired, orphan)
			continue
		}
		kept = append(kept, orphan)
	}
	d.orphans = kept
	d.mu.Unlock()
	if len(expired) > 0 {
		d.saveOrphans()
	}
	for _, orphan := range expired {
		orphan.setState("failed", fmt.Sprintf("no %s session opened within %s", orphan.target, launchWait))
	}
}

func (d *daemon) pushSessions() {
	d.pushMu.Lock()
	defer d.pushMu.Unlock()
	views, terminals, dead := d.views(), d.terminalViews(), d.deadList()
	d.fanout(func(cl *client) frame { return cl.sessionsFrameFor(views, terminals, dead) })
}

func (d *daemon) broadcast(message frame) {
	d.fanout(func(*client) frame { return message })
}

// fanout offers each subscriber the frame built for it, so a frame can differ
// by who is reading. frameFor runs outside d.mu.
func (d *daemon) fanout(frameFor func(*client) frame) {
	d.mu.Lock()
	subscribers := make(map[*conn]*client, len(d.subscribers))
	for c, cl := range d.subscribers {
		subscribers[c] = cl
	}
	d.mu.Unlock()
	for c, cl := range subscribers {
		message := frameFor(cl)
		if message.Type == "" {
			continue
		}
		if !c.offer(message) {
			d.mu.Lock()
			delete(d.subscribers, c)
			d.mu.Unlock()
			c.closeFor("its outbox of broadcast frames was full, so its reader had stalled")
		}
	}
}

// broadcastWeb offers message to subscribed browsers and the app only.
func (d *daemon) broadcastWeb(message frame) {
	d.fanout(func(cl *client) frame {
		if !cl.web {
			return frame{}
		}
		return message
	})
}

// broadcastMessage pushes a message state change, with the body only for a peer
// that may type. See .agents/skills/tooling-aterm-client/references/message-text.md.
func (d *daemon) broadcastMessage(snapshot peerMessage, text string, cut bool) {
	under := d.descender(d.sessionRoots())
	d.fanout(func(cl *client) frame {
		shown := snapshot
		if text != "" && d.typingRefusalVia(cl, "", under) == nil {
			shown.Text, shown.TextCut = text, cut
		}
		return frame{Type: "message", Message: &shown}
	})
}

// insideSession reports whether pid runs under a session this daemon started,
// an unreadable pid counting as inside. See docs/aterm-daemon.md.
func (d *daemon) insideSession(pid int) bool {
	return d.descendsFrom(pid, d.sessionRoots())
}

func (d *daemon) sessionRoots() map[int]bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	roots := map[int]bool{}
	for _, s := range d.sessions {
		roots[s.pid] = true
	}
	return roots
}

// clientDescendsFrom is descendsFrom for a connection held by several pids.
// A remote device never descends, and a local peer left unnamed counts as under.
func (d *daemon) clientDescendsFrom(cl *client, roots map[int]bool) bool {
	return clientUnder(cl, d.descender(roots))
}

func clientUnder(cl *client, under func(pid int) bool) bool {
	if cl.remote {
		return false
	}
	if cl.seatUID {
		return true
	}
	if len(cl.pids) == 0 {
		return true
	}
	for _, pid := range cl.pids {
		if under(pid) {
			return true
		}
	}
	return false
}

// typingRefusal is the typing guard for what is Kai's to do, as a refusal a
// client can show: nil when the peer may, otherwise message with a reason.
func (d *daemon) typingRefusal(cl *client, message string) error {
	return d.typingRefusalVia(cl, message, d.descender(d.sessionRoots()))
}

// typingRefusalVia is typingRefusal with the process walk handed in, so several
// peers can be judged against one reading of the process table.
func (d *daemon) typingRefusalVia(cl *client, message string, under func(pid int) bool) error {
	if cl.remote {
		if d.users.Unlocked(cl) {
			return nil
		}
		return withReason(reasonPasskeyRequired, errors.New("unlock this device with its passkey or device key before it types"))
	}
	if !clientUnder(cl, under) {
		if d.loopbackLocked(cl) {
			return withReason(reasonPasskeyRequired, errors.New("unlock this browser with its passkey or device key before it types"))
		}
		return nil
	}
	if len(cl.pids) == 0 {
		return withReason(reasonPeerUnread, errors.New("the daemon could not tell which process this connection is, so it cannot type"))
	}
	return withReason(reasonSessionDescendant, errors.New(message))
}

// loopbackLocked says a browser on this host has not yet proved a person is there. A
// process outside every session otherwise types as the operator. COI-3569.
func (d *daemon) loopbackLocked(cl *client) bool {
	return d.loopbackUnlock && cl.web && !cl.remote && !d.users.Unlocked(cl)
}

// typingStanding is the answer a welcome carries, so a client can show its
// read-only state before a keystroke is refused. Each frame is still judged.
func (d *daemon) typingStanding(cl *client) *typingStanding {
	standing := &typingStanding{Allowed: true}
	if err := d.typingRefusal(cl, ""); err != nil {
		standing = &typingStanding{Reason: reasonFor(err)}
	}
	if cl.remote || (d.loopbackUnlock && cl.web) {
		standing.Passkey, standing.DeviceKey = d.users.Standing(cl)
	}
	return standing
}

// descendsFrom reports whether pid is one of roots or runs under one. An
// unreadable pid or process table counts as under, the cautious answer.
func (d *daemon) descendsFrom(pid int, roots map[int]bool) bool {
	return d.descender(roots)(pid)
}

// descender is descendsFrom for many pids against one reading of the process
// table, taken on the first pid that needs it.
func (d *daemon) descender(roots map[int]bool) func(pid int) bool {
	var parents map[int]int
	var read, readable bool
	return func(pid int) bool {
		if pid <= 0 {
			return true
		}
		if !read {
			read = true
			if entries, err := d.processes(); err == nil {
				readable, parents = true, make(map[int]int, len(entries))
				for _, entry := range entries {
					parents[entry.PID] = entry.PPID
				}
			}
		}
		if !readable {
			return true
		}
		seen := map[int]bool{}
		for current := pid; current > 1 && !seen[current]; current = parents[current] {
			if roots[current] {
				return true
			}
			seen[current] = true
		}
		return false
	}
}

// pendingSend is a message on its way. Its state is read by the sender's
// reply, the sessions channel, and the delivering session, so it locks itself.
type pendingSend struct {
	mu   sync.Mutex
	msg  peerMessage
	text string
	// replyTo is what send_message takes to answer a peer seat, "" for a notice or a person.
	replyTo string
	// shown is the head of the body a typing peer's `message` frame carries,
	// and cut says the body was longer. See bodyHead.
	shown  string
	cut    bool
	target string
	fresh  bool
	// launched is a message a new seat took as it opened.
	launched bool
	done     chan struct{}
	once     sync.Once
	d        *daemon
	// sender, armed and receiptSent drive the receipt. See receipt.go.
	sender      *ptySession
	armed       bool
	receiptSent bool
	// lost runs when a queued message fails. See whenLost.
	lost func()
	// notifyIdle asks for one line in the sender when the target goes idle.
	notifyIdle bool
	// remote is a sender on another host, told over the mesh in sender's place.
	remote *remoteSender
	// human is a composer send: unstamped, not held behind Kai's typing, no `message`
	// event or inbox entry. paths go ahead of text. See references/compose.md.
	human bool
	paths []string
	// direct is words Kai herself sent: a composer send or the owner's page reply. Only
	// these make a turn a direct request. See daemon_launch_gate.go.
	direct bool
	// note rides on "delivered", set by the one goroutine typing the message.
	note string
	// typed is that the text reached the seat's box, so a failure after it may still
	// have been taken (COI-5022).
	typed bool
	// opens is that this message asked for a seat to be opened, set on launching.
	opens bool
}

// markTyped records, before a failure is reported, that the text was typed.
func (p *pendingSend) markTyped() {
	p.mu.Lock()
	p.typed = true
	p.mu.Unlock()
}

func (p *pendingSend) setState(state, reason string) {
	p.mu.Lock()
	// A drop can settle a message the delivery loop still holds a pointer to.
	if finalState(p.msg.State) && !finalState(state) {
		p.mu.Unlock()
		return
	}
	changed := p.msg.State != state || p.msg.Reason != reason
	p.msg.State, p.msg.Reason = state, reason
	p.opens = p.opens || state == "launching"
	var lost func()
	if state == "failed" {
		lost, p.lost = p.lost, nil
	}
	snapshot := p.msg
	snapshot.SentAt = snapshot.sentAt()
	p.mu.Unlock()
	if finalState(state) {
		p.once.Do(func() { close(p.done) })
	}
	if lost != nil {
		go lost()
	}
	if changed && p.d != nil && !p.human {
		p.d.broadcastMessage(snapshot, p.shown, p.cut)
	}
	if finalState(state) {
		p.sendReceipt()
	}
	if state == "delivered" && p.d != nil {
		p.d.timerDone(snapshot.ID)
	}
	if state == "failed" && p.d != nil && p.wasTyped() {
		p.d.timerTyped(snapshot.ID, reason)
	}
	if changed && state == "delivered" && p.notifyIdle {
		p.watchIdle()
	}
}

func (p *pendingSend) wasTyped() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.typed
}

// whenLost runs then if the message fails later. One failed now is the caller's to see.
func (p *pendingSend) whenLost(then func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !finalState(p.msg.State) {
		p.lost = then
	}
}

func (p *pendingSend) snapshot() peerMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	snapshot := p.msg
	snapshot.SentAt = snapshot.sentAt()
	return snapshot
}

func randomID(size int) string {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	return hex.EncodeToString(raw)
}
