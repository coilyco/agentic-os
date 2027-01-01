package main

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	scrollbackLimit = 1 << 20
	// A TUI reading a paste as a burst takes an Enter that arrives with it as
	// a newline, so the Enter waits. See docs/aterm-daemon.md.
	submitDelay = 300 * time.Millisecond
	// Kai typing inside this window holds a message outright.
	typingHold = 1500 * time.Millisecond
)

// cardGrace is how long a card that left the screen still holds messages, since a
// repaint erases a dialog before it draws it again (COI-3243).
var cardGrace = 1500 * time.Millisecond

// terminalQuery matches output a terminal answers: status, attribute, version,
// mode, window, color, setting, capability, and kitty graphics queries.
var terminalQuery = regexp.MustCompile("\x1b\\[(?:\\??[0-9;]*n|[>=]?[0-9;]*c|>[0-9;]*q|\\?u|\\??[0-9;]*\\$p|(?:1[13-689]|2[01])t)" +
	"|\x1b\\](?:4;[0-9]+|1[0-9]|52;[a-z]*);\\?(?:\x07|\x1b\\\\)" +
	"|\x1bP[$+]q[^\x1b]*\x1b\\\\" +
	"|\x1b_G[^\x1b]*a=q[^\x1b]*\x1b\\\\")

// withoutQueries turns each query a late client's terminal would answer as typed input
// into NULs, which draw nothing, so every byte keeps its stream offset.
func withoutQueries(history []byte) []byte {
	clean := append([]byte(nil), history...)
	for _, at := range terminalQuery.FindAllIndex(clean, -1) {
		clear(clean[at[0]:at[1]])
	}
	return clean
}

// decset matches a private mode set or reset. 2004 among its parameters is
// bracketed paste, which a TUI turns on to tell a paste from typing.
var decset = regexp.MustCompile("\x1b\\[\\?([0-9;]*)([hl])")

// degradedMark is agent-compose naming the startup steps a launch went without.
// See docs/aterm-daemon.md.
var degradedMark = regexp.MustCompile("\x1b\\]7750;agent-compose;degraded=([A-Za-z0-9,_-]*)(?:\x07|\x1b\\\\)")

// scanTail is how much of a chunk's end is kept for a sequence split across reads.
const scanTail = 256

type ptySession struct {
	d        *daemon
	name     string
	role     string
	identity string
	seat     string
	token    string
	// kind is kindTerminal for a plain shell, empty for a seat. A terminal has no
	// token, delivery loop or screen, and lives in daemon.terminals.
	kind string
	cwd  string
	// label is what the client that opened a terminal called it. Opaque, kept
	// in the holder so a restart adopts it.
	label string
	// origin is how the launcher said the seat started. See knownOrigin.
	origin  string
	pid     int
	started time.Time
	// launcher names the seat whose new-instance send opened this one, and is empty for
	// a seat a person opened. Guarded by mu.
	launcher string
	// mcpApps is whether the launch opted in to the MCP Apps gateway.
	mcpApps bool
	// heldGateways are the servers the holder kept from the daemon before this
	// one, restored once by adoptHolders.
	heldGateways map[string]gatewaySpec
	// holder is the connection to the aterm hold process that owns the PTY
	// and the child. It outlives this daemon, which adopts it again.
	holder     *conn
	finishOnce sync.Once

	// writeMu covers one write to the PTY and never a wait, so a person's key is behind
	// at most that write. deliverMu keeps a typed command out of a delivery.
	writeMu   sync.Mutex
	deliverMu sync.Mutex

	// imageMu serializes uploads and the cleanup, and imagesClosed is set once the
	// directory is gone so a late upload cannot recreate it. See daemon_image.go.
	imageMu      sync.Mutex
	imagesClosed bool
	// uploads are the files still arriving, by upload id. imageMu guards them.
	uploads map[string]*partialUpload

	// mediaMu guards the seat's kept files, which are copies in its own directory. See
	// daemon_media.go. showMu guards shown, the times it asked to show one.
	mediaMu     sync.Mutex
	media       []mediaItem
	mediaBytes  int64
	mediaClosed bool
	showMu      sync.Mutex
	shown       []time.Time

	// fileRoots are the directories the launch named besides its cwd, where a seat
	// may register an artifact source from.
	fileRoots []string

	// openMu guards opened, the times this seat asked to open an address.
	openMu sync.Mutex
	opened []time.Time

	// stream is held over a change to the output stream and the writes that tell the
	// clients, so output, size and replay reach each in one order. Taken before mu.
	stream  sync.Mutex
	mu      sync.Mutex
	clients map[*conn]bool
	// size is what each client can show and the PTY size chosen from it.
	size         sizeState
	scrollback   []byte
	outputOffset int64
	// sizes is the size each part of the scrollback was drawn at, and replayEnd where
	// the holder's replay ends, before which no size change can have happened here.
	sizes     sizeMarks
	replayEnd int64
	modeTracker
	lastOutput time.Time
	lastInput  time.Time
	// turnDirect is that the latest input to the seat was Kai's own. Guarded by mu.
	turnDirect bool
	// edits counts a person's keys that changed the box, and editedLast is the latest.
	edits      uint64
	editedLast time.Time
	// blockedTold and blockedTried are the director notice's, see daemon_blocked.go.
	blockedTold  bool
	blockedTried time.Time
	// alert is what the operator has heard about mail held here, see daemon_queued_alert.go.
	alert queueAlert
	// limitDone is what the daemon did about a usage-limit menu, see usage_limit_answer.go.
	limitDone limitAnswered
	// autoResume is the seat's opt-in to a "continue" once its limit is over, and resumedFor
	// the limit reset it last fired for, so one limit event sends one (COI-4042).
	autoResume bool
	resumedFor time.Time
	// promptSeen is when the seat's promptMarks text first showed, and promptTail
	// keeps a mark split across two chunks.
	promptSeen time.Time
	promptTail []byte
	// pasteSince is when this daemon first saw paste turned on, zero for an adopted seat.
	pasteSince time.Time
	// cardUp is whether the last chunk left a card up, cardLost when a chunk last took one
	// off. One screen read cannot say a card closed, so cardReason adds a grace.
	cardUp   bool
	cardLost time.Time
	// startupCard is whether a card showed before the harness's prompt mark did.
	startupCard bool
	// scr is the screen the output so far draws, read for the session's state.
	scr   *screen
	draft int
	// draftShown is the last draft reading pushed to clients.
	draftShown bool
	// leftover is a message of the daemon's own that may still sit in the box.
	leftover string
	keys     keyState
	pending  []*pendingSend
	// parked is a message typed into a busy seat's box that the seat has not taken.
	parked *parkedSend
	// inbox keeps what enqueue accepted, for a seat that reads over MCP.
	inbox inbox
	// composerSends is what the composer had typed lately, guarded by mu.
	composerSends []typedSend
	// echoes is typed messages that quote card words, guarded by mu (card_echo.go).
	echoes []string
	// mailMu orders writes of the mail file. See mail.go.
	mailMu              sync.Mutex
	mailFile            string
	mailReady, mailShut bool
	// sending is the message submit is writing. finish leaves it to submit,
	// since a session that exited mid-write has already taken the bytes.
	sending *pendingSend
	// submitHeld, when set, runs after a message is typed and before submit reads
	// the box. Only a test sets it, to end the session mid-write (COI-2526).
	submitHeld func()
	wake       chan struct{}
	done       chan struct{}
	// loops are the holder reader, exit watch and delivery loop, which a shutdown waits
	// for (COI-3581, COI-6300).
	loops sync.WaitGroup
	// forgotten closes once the daemon has dropped the session's name, which is
	// after done: a reply that the name is free waits on this one.
	forgotten chan struct{}
	exitCode  int
	// finished is set once finish has drained the queue, so enqueue stops adding to it.
	finished bool
	// endedBy says why the session ended, when the daemon knows: endedByClose and the rest.
	endedBy string
	// released is a daemon letting go of a session that keeps running.
	released bool
	// context is the last context reading, kept across rounds that read nothing.
	context      *contextView
	contextFile  contextSource
	contextRetry time.Time
	// limit is a codex seat's last turn stopped on its usage limit, read with context.
	limit *limitReading
	// lastReply is kept across rounds, and replySig is the transcript it was read at.
	lastReply string
	replySig  fileSig
	// lastReplyText is the reply cut to maxLastReplyBytes, lastReplyCut whether it was
	// cut, and lastReplyAt when it finished. See refreshReply.
	lastReplyText string
	lastReplyCut  bool
	lastReplyAt   time.Time
	// stateNow is the state last seen and stateSince when it began. A state's start
	// before the daemon first saw it is unknown, so a restart counts from the restart.
	stateNow   string
	stateSince time.Time
	// progStatus is what the seat's program reported over OSC 7501 (COI-6290).
	progStatus programStatus
	// screenNow is the detector's finer reading, pushed when it flips. See detectScreen.
	screenNow string
	// notices and settings are what the harness shows its user beyond the transcript.
	// See harness_state.go.
	notices  noticeState
	settings settingsState
	// reading and observed keep the regex work on the screen text while it holds still.
	reading  screenReading
	observed observedMemo
	// menuNow is the select menu the screen shows, menuID its id for this seat, and
	// menuTyping an answer's keys still going out. See daemon_menu.go.
	menuNow    *menu
	menuID     string
	menuSeq    int
	menuTyping bool
	// activity is the line a seat set with `treectl activity`, and activityAt when.
	// Only that frame writes it, never the screen. See daemon_activity.go.
	activity   string
	activityAt time.Time
	// conversation is the harness conversation this seat holds, empty when unknown.
	// A timer follows it across a relaunch. See daemon_timers.go.
	conversation string
	// life dates the draft in the box and holds what a stash of it needs.
	life draftLife
}

// keyState carries a partly read escape sequence across input chunks.
type keyState struct {
	escape  bool
	csi     bool
	ss3     bool
	params  []byte
	inPaste bool
	paste   []byte
	// str is an OSC, DCS, APC, PM or SOS string, which runs to BEL or ST.
	str    bool
	strEsc bool
	// skip counts the raw bytes after an X10 mouse report's CSI M.
	skip int
	// escs counts Escape presses in a row, escCounted that a chunk ending on a lone
	// ESC already counted it. See references/kai-draft.md.
	escs       int
	escCounted bool
	// tail is the text the counted keys add up to, partial a character still arriving,
	// and lost that the cursor may have left its end. See draft_keys.go.
	tail    []rune
	partial []byte
	lost    bool
	// recalled is a draft no key typed, searching an open history search.
	recalled  bool
	searching bool
	// kept is a count an Enter did not zero, boxRead that the empty box has been read
	// on this seat. See draft_box.go.
	kept    bool
	boxRead bool
}

// startPTYSession starts a holder for the spawn and attaches to it. The
// session's environment goes to the holder over a pipe, never to disk.
func startPTYSession(d *daemon, name string, message frame) (*ptySession, error) {
	if len(message.Argv) == 0 {
		return nil, withExit(exitUsage, errors.New("spawn needs an argv"))
	}
	if d.holdDir == "" {
		return nil, errors.New("this daemon has no directory for session holders")
	}
	if err := ensureSocketDir(d.holdDir); err != nil {
		return nil, err
	}
	var token, suffix string
	env := message.Env
	if message.Kind == kindTerminal {
		// No token: nothing inside a shell may speak as a seat.
		suffix = randomID(3)
	} else {
		token = randomID(24)
		env, suffix = d.withGuardShims(d.withOpenShims(d.withCDPEndpoint(d.withDaemonSocket(d.withSubagentCap(d.withSeatEnv(sessionEnv(message.Env, name, token)))), token))), token[:6]
	}
	env = withSessionOrigin(env, message.Origin)
	var asSeat string
	if d.seatUser != nil && message.Kind != kindTerminal {
		asSeat = d.seatUser.String()
	}
	spec := frame{
		Type: "spawn", Session: name, Role: message.Role, Identity: message.Identity, Seat: message.Seat,
		Kind: message.Kind, Argv: message.Argv, Env: env, Cwd: message.Cwd,
		Rows: message.Rows, Cols: message.Cols, Token: token, Label: message.Label, Origin: knownOrigin(message.Origin),
		MCPApps:  token != "" && slices.Contains(message.Env, mcpAppsEnv+"=1"),
		SeatUser: asSeat,
	}
	// A pool name recurs, and a lingering holder removes its socket as it goes.
	socket := holdSocketPath(d.holdDir, name+"~"+suffix)
	if _, err := startHolder(socket, spec); err != nil {
		return nil, err
	}
	s, err := d.connectHolder(socket, false)
	if err != nil {
		return nil, fmt.Errorf("attach to the holder of %s: %w", name, err)
	}
	s.fileRoots = envDirs(message.Env, "AOS_NATIVE_SESSION_ROOT", "TMPDIR")
	return s, nil
}

// connectHolder attaches to a holder with replay, and watch then reads it. An adopted
// session's typing state is unknown, so a message waits out the typing hold.
func (d *daemon) connectHolder(socket string, adopted bool) (*ptySession, error) {
	raw, err := net.DialTimeout("unix", socket, 2*time.Second)
	if err != nil {
		return nil, err
	}
	c := newConn(raw)
	_ = raw.SetDeadline(time.Now().Add(holdStartWait))
	fail := func(err error) (*ptySession, error) {
		_ = c.Close()
		return nil, err
	}
	if err := c.write(frame{Type: "hello", Format: holdFormat, Version: version}); err != nil {
		return fail(err)
	}
	welcome, err := c.read()
	if err != nil {
		return fail(err)
	}
	if welcome.Type != "welcome" || welcome.Format != holdFormat {
		return fail(fmt.Errorf("holder speaks %q, this daemon speaks %s: %s", welcome.Format, holdFormat, welcome.Error))
	}
	if err := c.write(frame{Type: "attach", Replay: true, HeldViews: adopted}); err != nil {
		return fail(err)
	}
	attached, err := c.read()
	if err != nil {
		return fail(err)
	}
	if attached.Type != "attached" || attached.Hold == nil {
		return fail(fmt.Errorf("holder answered %q to an attach", attached.Type))
	}
	_ = raw.SetDeadline(time.Time{})
	info := attached.Hold
	now := time.Now()
	s := &ptySession{
		d:            d,
		name:         info.Name,
		role:         info.Role,
		identity:     info.Identity,
		seat:         info.Seat,
		token:        info.Token,
		kind:         info.Kind,
		cwd:          info.Cwd,
		label:        info.Label,
		origin:       info.Origin,
		mcpApps:      info.MCPApps,
		heldGateways: info.Gateways,
		pid:          info.PID,
		started:      info.Started,
		holder:       c,
		clients:      map[*conn]bool{},
		outputOffset: info.ReplayStart,
		lastOutput:   now,
		wake:         make(chan struct{}, 1),
		done:         make(chan struct{}),
		forgotten:    make(chan struct{}),
	}
	s.replayEnd, s.sizes = info.ReplayEnd, info.Sizes
	// A holder from before it kept sizes says only the one the program has now.
	if len(s.sizes) == 0 {
		s.sizes = s.sizes.add(info.ReplayStart, clampSize(info.Rows, 24), clampSize(info.Cols, 80))
	}
	s.paste, s.pasteSeen, s.degraded = info.Paste, info.PasteSeen, append([]string(nil), info.Degraded...)
	s.mailFile = mailBeside(socket)
	s.inbox.changed, s.mailReady = s.saveMail, !adopted
	if adopted {
		s.lastInput = now
	}
	// A shell has no state to classify and nothing queued to deliver.
	if s.kind != kindTerminal {
		s.scr = newScreen(clampSize(info.Rows, 24), clampSize(info.Cols, 80))
	}
	return s, nil
}

// watch starts reading the holder, which is how a session learns it ended. Call it once
// the daemon holds the name: an earlier exit is forgotten before it is held (COI-4771).
func (s *ptySession) watch() {
	s.loops.Go(s.readHold)
	s.loops.Go(func() { s.waitEnded(neverLimit, childPollEvery) })
	if s.kind != kindTerminal {
		s.loops.Go(s.deliverLoop)
	}
}

// loopsStopped waits up to grace for the session's loops to return after it ends.
func (s *ptySession) loopsStopped(grace time.Duration) {
	stopped := make(chan struct{})
	go func() {
		s.loops.Wait()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(grace):
	}
}

// readHold feeds the holder's output into the session until it exits. A
// holder that goes without an exit frame took its child with it.
func (s *ptySession) readHold() {
	defer s.d.guard("holder reader")
	for {
		message, err := s.holder.read()
		if err != nil {
			s.mu.Lock()
			released := s.released
			s.mu.Unlock()
			if !released {
				s.noteEnd(endedByLost)
				s.finish(1)
			}
			return
		}
		switch message.Type {
		case "output":
			s.output(message.Data)
		case "view_set":
			s.d.restoreView(s, message)
		case "view_update_set":
			s.d.restoreViewUpdate(s, message)
		case "exit":
			s.finish(message.Code)
			return
		}
	}
}

// writePTY types bytes into the session through its holder.
func (s *ptySession) writePTY(data []byte) error {
	if s.holder == nil {
		return errors.New("the session has no holder")
	}
	return s.holder.write(frame{Type: "input", Data: data})
}

// withSessionOrigin marks a headless spawn, and drops a mark inherited from one.
func withSessionOrigin(environ []string, origin string) []string {
	kept := make([]string, 0, len(environ)+1)
	for _, entry := range environ {
		if key, _, _ := strings.Cut(entry, "="); key != sessionOriginEnv {
			kept = append(kept, entry)
		}
	}
	if origin == originHeadless {
		kept = append(kept, sessionOriginEnv+"="+originHeadless)
	}
	return kept
}

// sessionEnv replaces, so a window opened from inside a session cannot carry its token.
// A missing TERM is named, or claude draws nothing faint (COI-4464).
func sessionEnv(environ []string, name, token string) []string {
	unnamed := envValue(environ, "TERM") == ""
	kept := make([]string, 0, len(environ)+4)
	for _, entry := range environ {
		key, _, _ := strings.Cut(entry, "=")
		if key == sessionTokenEnv || key == sessionNameEnv || (unnamed && key == "TERM") {
			continue
		}
		kept = append(kept, entry)
	}
	if unnamed {
		kept = append(kept, "TERM=xterm-256color")
		if envValue(environ, "COLORTERM") == "" {
			kept = append(kept, "COLORTERM=truecolor")
		}
	}
	return append(kept, sessionTokenEnv+"="+token, sessionNameEnv+"="+name)
}

// lookPathIn resolves against the client's PATH, since exec would use the
// daemon's, and the daemon may have started from a different shell.
func lookPathIn(name string, environ []string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	path := ""
	for _, entry := range environ {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			path = value
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%q is not on the session's PATH", name)
}

func clampSize(value, fallback int) int {
	if value <= 0 || value > 1000 {
		return fallback
	}
	return value
}

func (s *ptySession) output(chunk []byte) {
	s.stream.Lock()
	s.mu.Lock()
	offset := s.outputOffset
	s.outputOffset += int64(len(chunk))
	s.lastOutput = time.Now()
	pasteBefore := s.paste
	degradedBefore := len(s.degraded)
	pasteSeenBefore := s.pasteSeen
	s.scanModes(chunk)
	probe := s.kind != kindTerminal && s.progStatus.scan(chunk, s.lastOutput)
	// A holder's replay is old output, so a probe in it is not a program waiting now.
	probe = probe && offset >= s.replayEnd
	if !pasteSeenBefore && s.pasteSeen {
		s.pasteSince = s.lastOutput
	}
	promptBefore := s.promptSeen.IsZero()
	s.scanPrompt(chunk, s.lastOutput)
	s.scrollback = append(s.scrollback, chunk...)
	if s.scr != nil {
		s.scr.write(chunk)
		s.noteCard()
		s.notePromptScreen(s.lastOutput)
	}
	promptShown := promptBefore && !s.promptSeen.IsZero()
	if over := len(s.scrollback) - scrollbackLimit; over > 0 {
		s.scrollback = append([]byte(nil), s.scrollback[cutPoint(s.scrollback, over):]...)
		s.sizes = s.sizes.trim(s.outputOffset - int64(len(s.scrollback)))
	}
	clients := s.clientList()
	pasteChanged := pasteBefore != s.paste
	degradedChanged := degradedBefore != len(s.degraded)
	s.mu.Unlock()
	lost := writeTo(clients, frame{Type: "output", Session: s.name, Data: chunk, Offset: offset})
	s.stream.Unlock()
	s.detachAll(lost)
	if probe {
		_ = s.writePTY(statusReply)
	}
	if s.kind == kindTerminal {
		return
	}
	if pasteChanged || promptShown {
		s.nudge()
	}
	if pasteChanged || degradedChanged {
		s.d.pushSessions()
	}
}

// noteCard follows whether a card is on the screen, chunk by chunk, so the moment one
// leaves is known even when nothing asks during it. Caller holds mu.
func (s *ptySession) noteCard() {
	if len(heldScreensOf(s.seat)) == 0 {
		return
	}
	up := showsCard(s.seat, strings.Join(s.cardLines(s.scr.text()), "\n"))
	if s.cardUp && !up {
		s.cardLost = s.lastOutput
	}
	if _, marked := promptMarks[s.seat]; up && marked && s.promptSeen.IsZero() {
		s.startupCard = true
	}
	s.cardUp = up
}

// notePromptScreen counts the prompt seen once the screen shows the seat's input box and
// no card, since a card's options draw a ❯ under a rule too. Caller holds mu.
func (s *ptySession) notePromptScreen(now time.Time) {
	mark, ok := promptScreens[s.seat]
	if !ok || !s.promptSeen.IsZero() || s.cardUp {
		return
	}
	if mark.MatchString(strings.Join(s.scr.text(), "\n")) {
		s.promptSeen, s.promptTail = now, nil
	}
}

func (s *ptySession) scanModes(chunk []byte) { s.modeTracker.scan(chunk) }

// scanPrompt notes when the seat's prompt mark first shows. Caller holds mu.
func (s *ptySession) scanPrompt(chunk []byte, now time.Time) {
	mark, marked := promptMarks[s.seat]
	if !marked || !s.promptSeen.IsZero() {
		return
	}
	combined := append(append([]byte(nil), s.promptTail...), chunk...)
	if bytes.Contains(combined, mark) {
		s.promptSeen = now
		s.promptTail = nil
		return
	}
	if keep := len(mark) - 1; len(combined) > keep {
		combined = combined[len(combined)-keep:]
	}
	s.promptTail = combined
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// finish records the exit once and tells the holder it can go.
func (s *ptySession) finish(code int) {
	s.finishOnce.Do(func() {
		s.mu.Lock()
		s.exitCode = code
		by := s.endedBy
		clients := s.clientList()
		var pending []*pendingSend
		for _, p := range s.pending {
			if p != s.sending {
				pending = append(pending, p)
			}
		}
		s.pending, s.finished = nil, true
		if s.parked != nil {
			pending = append(pending, s.parked.p)
			s.parked = nil
		}
		s.activity, s.activityAt = "", time.Time{}
		words := s.lastWords()
		gone := s.dropMenuLocked()
		s.mu.Unlock()
		close(s.done)
		if s.d != nil {
			s.d.pushMenus(gone)
		}
		s.dropMail()
		_ = s.holder.write(frame{Type: "release"})
		_ = s.holder.Close()
		s.sendTo(clients, frame{Type: "exit", Session: s.name, Code: code, EndedBy: by})
		for _, p := range pending {
			why := s.neverTaken(p, code, by, words)
			if p.launched {
				s.d.logf("%s", why)
			}
			p.setState("failed", why)
		}
		s.d.logf("session %s (pid %d) exited %d", s.name, s.pid, code)
		s.d.forget(s)
		close(s.forgotten)
	})
}

// letGo detaches from a session that keeps running, as a daemon stopping does.
func (s *ptySession) letGo() {
	s.mu.Lock()
	s.released = true
	s.mu.Unlock()
	// After released, so no delivery can start between this write and the close.
	s.shutMail()
	_ = s.holder.Close()
}

// cleanExitGrace is how long a typed exit gets before the signal.
var cleanExitGrace = 10 * time.Second

// askToExit types the harness's own exit and waits, only at an idle prompt with no
// draft, since elsewhere the line would answer a card or join the draft.
func (s *ptySession) askToExit() bool {
	command, known := exitCommandOf(s.seat)
	if !known {
		return false
	}
	s.mu.Lock()
	drafted := s.boxTouched()
	s.mu.Unlock()
	if drafted || s.view().State != stateIdle {
		return false
	}
	if err := s.typeCommand(command); err != nil {
		return false
	}
	select {
	case <-s.done:
		return true
	case <-time.After(cleanExitGrace):
		s.d.logf("session %s (pid %d) ignored %s for %s", s.name, s.pid, command, cleanExitGrace)
		return false
	}
}

// exitFrameGrace is how long a child that no longer exists gets for its holder's
// exit frame to arrive before the daemon ends the session on its own say.
var exitFrameGrace = time.Second

// childPollEvery paces the watch that runs for a session's whole life, and
// closePollEvery paces the one a close runs while it waits.
const (
	childPollEvery = 2 * time.Second
	closePollEvery = 100 * time.Millisecond
	neverLimit     = time.Duration(1<<63 - 1)
)

// childGone reports that the session's child no longer exists. A zombie still
// does, and the holder reaps its child before it reports the exit.
func (s *ptySession) childGone() bool {
	return s.pid > 0 && errors.Is(syscall.Kill(s.pid, 0), syscall.ESRCH)
}

// waitEnded waits up to limit for the session to end. A child gone for exitFrameGrace
// with no holder exit frame ends it here (COI-2515).
func (s *ptySession) waitEnded(limit, poll time.Duration) bool {
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	var goneSince time.Time
	for {
		select {
		case <-s.done:
			return true
		case <-deadline.C:
			return false
		case <-tick.C:
			if !s.childGone() {
				goneSince = time.Time{}
				continue
			}
			if goneSince.IsZero() {
				goneSince = time.Now()
			}
			if time.Since(goneSince) >= exitFrameGrace {
				s.d.logf("session %s (pid %d) is gone and its holder sent no exit", s.name, s.pid)
				s.noteEnd(endedByLost)
				s.finish(1)
				return true
			}
		}
	}
}

// Why a session ended. A window holds its last screen for a failure, never for
// an end someone asked for, and a lost holder marks the seat dead (COI-3799).
const (
	endedByClose  = "close"
	endedByReload = "reload"
	endedByLost   = "lost"
)

// endedOnPurpose is an end someone asked for, so a window closes on it whatever the code.
func endedOnPurpose(by string) bool { return by == endedByClose || by == endedByReload }

// noteEnd keeps the first reason, so a close that finds the holder gone stays a close.
func (s *ptySession) noteEnd(by string) {
	s.mu.Lock()
	if s.endedBy == "" {
		s.endedBy = by
	}
	s.mu.Unlock()
}

// endFor is end with the reason the window and the ledger read.
// endReason reads endedBy under the session lock.
func (s *ptySession) endReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endedBy
}

func (s *ptySession) endFor(by string) {
	s.noteEnd(by)
	s.end()
}

// end asks the harness to quit, then stops it the way closing its terminal
// would, then harder.
func (s *ptySession) end() {
	if s.askToExit() {
		return
	}
	// A shell ignores SIGTERM when interactive, and exits on the hangup closing
	// its window would send.
	stop := syscall.SIGTERM
	if s.kind == kindTerminal {
		stop = syscall.SIGHUP
	}
	_ = syscall.Kill(-s.pid, stop)
	if s.waitEnded(terminateGrace, closePollEvery) {
		return
	}
	_ = syscall.Kill(-s.pid, syscall.SIGKILL)
	if !s.waitEnded(time.Second+exitFrameGrace, closePollEvery) {
		s.d.logf("session %s (pid %d) would not end", s.name, s.pid)
	}
}

// clientList is the clients to fan out to. Caller holds mu.
func (s *ptySession) clientList() []*conn {
	clients := make([]*conn, 0, len(s.clients))
	for c := range s.clients {
		clients = append(clients, c)
	}
	return clients
}

func (s *ptySession) sendTo(clients []*conn, message frame) {
	s.detachAll(writeTo(clients, message))
}

// writeTo is the clients a frame did not reach. detach takes the size lock, so a
// caller holding that or stream detaches them after letting go.
func writeTo(clients []*conn, message frame) (lost []*conn) {
	for _, c := range clients {
		if err := c.write(message); err != nil {
			lost = append(lost, c)
		}
	}
	return lost
}

func (s *ptySession) detachAll(clients []*conn) {
	for _, c := range clients {
		s.detach(c)
	}
}

// attach registers a client and replays the scrollback. From is a stream offset
// a client already drew, so a reconnecting window gets only what it missed.
func (s *ptySession) attach(c *conn, replay bool, from int64) (sent int, failed bool) {
	s.stream.Lock()
	s.mu.Lock()
	s.clients[c] = true
	var history []frame
	if replay {
		history = s.replayFrames(from)
	}
	s.mu.Unlock()
	var lost []*conn
	for _, message := range history {
		if lost = writeTo([]*conn{c}, message); lost != nil {
			break
		}
		sent += len(message.Data)
	}
	s.stream.Unlock()
	s.detachAll(lost)
	return sent, lost != nil
}

// replayFrames is the history after from, with a `size` ahead of each part drawn at
// one, unless all of it was drawn at the size the program has now. Caller holds mu.
func (s *ptySession) replayFrames(from int64) []frame {
	history, offset := replayFrom(s, from)
	if len(history) == 0 {
		return nil
	}
	runs := s.sizes.split(history, offset)
	var now sizeMark
	if len(s.sizes) > 0 {
		now = s.sizes[len(s.sizes)-1]
	}
	sized := len(runs) > 1 || runs[0].rows != now.Rows || runs[0].cols != now.Cols
	var frames []frame
	for _, run := range runs {
		if sized {
			frames = append(frames, frame{Type: "size", Session: s.name, Rows: run.rows, Cols: run.cols})
		}
		frames = append(frames, frame{Type: "output", Session: s.name, Data: run.data, Offset: run.offset})
	}
	// A size changed since the last byte, so nothing above says it.
	if last := runs[len(runs)-1]; sized && (last.rows != now.Rows || last.cols != now.Cols) {
		frames = append(frames, frame{Type: "size", Session: s.name, Rows: now.Rows, Cols: now.Cols})
	}
	return frames
}

// replayFrom is the scrollback after offset from, without terminal queries, and
// the stream offset it starts at. Caller holds mu.
func replayFrom(s *ptySession, from int64) ([]byte, int64) {
	held := s.scrollback
	if start := s.outputOffset - int64(len(held)); from > start {
		if from >= s.outputOffset {
			held = nil
		} else {
			held = held[from-start:]
		}
	}
	return withoutQueries(held), s.outputOffset - int64(len(held))
}

func (s *ptySession) detach(c *conn) {
	s.mu.Lock()
	delete(s.clients, c)
	s.mu.Unlock()
	s.forgetSize(c)
}

// typeInput is a person at a client. It is the only path that is not stamped.
func (s *ptySession) typeInput(data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	// Read before the write, which may be the key that closes the card.
	s.mu.Lock()
	atCard := s.cardShown()
	s.mu.Unlock()
	err := s.writePTY(data)
	if s.kind == kindTerminal {
		// Only the unsent-line count, which a stage reads (daemon_stage.go).
		s.mu.Lock()
		s.trackDraft(data)
		s.mu.Unlock()
		return err
	}
	s.mu.Lock()
	s.lastInput = time.Now()
	if !atCard && bytes.ContainsRune(data, '\r') {
		s.turnDirect = true
	}
	drafting, counted := s.unsentDraft() != draftNone, s.draft
	before := s.keys
	before.tail = slices.Clone(before.tail)
	if s.trackDraft(data) && !atCard {
		s.edits++
		s.editedLast = s.lastInput
	}
	// Keys at a card answer the card and never reach the box.
	if atCard && (s.draft > counted || s.followed()) {
		s.draft, s.keys.tail, s.keys.lost = counted, before.tail, before.lost
		s.keys.recalled, s.keys.searching, s.keys.kept = before.recalled, before.searching, before.kept
	}
	s.draftShown = s.unsentDraft() != draftNone
	flipped := drafting != s.draftShown
	s.noteDraftLocked(s.lastInput)
	s.mu.Unlock()
	s.nudge()
	if flipped {
		s.d.pushSessions()
	}
	return err
}

// typeCommand types a command and Enter into the session as a person would,
// without counting it as Kai's typing, so it does not hold the next message.
func (s *ptySession) typeCommand(command string) error {
	// Refused, not waited on: a client's frame loop calls this, so its keys would wait.
	if !s.deliverMu.TryLock() {
		return withExit(exitUsage, fmt.Errorf("a message is being typed into %s, so %s was not typed, try again", s.name, command))
	}
	defer s.deliverMu.Unlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.writePTY([]byte(command)); err != nil {
		return err
	}
	time.Sleep(submitDelay)
	return s.writePTY([]byte("\r"))
}

// trackDraft counts Kai's unsent line by references/kai-draft.md, and returns
// whether any key could have changed the box. Caller holds mu.
func (s *ptySession) trackDraft(data []byte) (edited bool) {
	keys := &s.keys
	for _, b := range data {
		switch {
		case keys.skip > 0:
			keys.skip--
		case keys.str:
			keys.str = !(b == 0x07 || (keys.strEsc && b == '\\'))
			keys.strEsc = b == 0x1b
		case keys.csi:
			keys.params = append(keys.params, b)
			if b >= 0x40 && b <= 0x7e {
				switch string(keys.params) {
				case "200~":
					keys.inPaste, edited = true, true
					keys.paste = keys.paste[:0]
				case "201~":
					keys.inPaste = false
					s.notePaste(string(keys.paste))
					keys.paste = nil
				case "M":
					keys.skip = 3
				default:
					edited = s.csiKey(keys.params) || edited
				}
				keys.csi, keys.params = false, nil
			}
		case keys.ss3:
			keys.ss3, edited = false, true
			keys.escs = 0
			if b == 'A' {
				s.recall()
			}
			s.loseCursor()
		case keys.escape && b == 0x1b:
			// The ESC before this one was a key of its own.
			if !keys.escCounted {
				s.escapeKey()
			}
			keys.escCounted = false
		case keys.escape:
			keys.escape, keys.escCounted = false, false
			keys.csi = b == '['
			keys.ss3 = b == 'O'
			keys.str = b == ']' || b == 'P' || b == '_' || b == '^' || b == 'X'
			if !keys.csi && !keys.ss3 && !keys.str {
				keys.escs, edited = 0, true // an Alt chord
				switch {
				case b == 0x7f:
					s.wordDelete(true)
				case b == '\r' && s.draft > 0:
					s.typed('\n') // Alt+Enter, a newline in the draft
				default:
					s.loseCursor()
				}
			}
		case b == 0x1b:
			keys.escape, keys.escCounted = true, false
		case keys.inPaste:
			if len(keys.paste) <= maxKeptPasteBytes {
				keys.paste = append(keys.paste, b)
			}
			switch {
			case b >= 0x80 && b < 0xc0:
				s.continued(b)
			case b == '\r':
				s.typed('\n')
			default:
				s.typedByte(b)
			}
			edited = true
		default:
			keys.escs, edited = 0, true
			switch {
			// Ctrl+J is a newline inside a followed harness's draft, not a send.
			case b == '\n' && s.followed():
				s.typed('\n')
			case b == '\r' || b == '\n' || b == 0x03:
				s.enterOrCancel()
			case s.followed() && (b == 0x10 || b == 0x12 || b == 0x19):
				s.chord(rune(b) + 'a' - 1)
			case b == 0x15:
				s.killLine()
			case b == 0x7f || b == 0x08:
				s.unType()
			case b == 0x17:
				s.wordDelete(false)
			case b >= 0x80 && b < 0xc0:
				s.continued(b)
			case b >= 0x20:
				s.typedByte(b)
			default:
				s.loseCursor()
			}
		}
	}
	if keys.escape && !keys.escCounted {
		s.escapeKey()
		keys.escCounted = true
	}
	return edited
}

// escapeKey is one press of Escape. Claude Code clears its input line on two in a
// row. A shell does not, nor does a followed harness, so their draft stays.
func (s *ptySession) escapeKey() {
	s.keys.escs++
	s.keys.searching = false
	if s.keys.escs >= 2 && s.kind != kindTerminal && !s.followed() {
		s.clearDraft()
		s.keys.escs = 0
	}
}

// csiKey reads a finished CSI sequence, returning whether it could change the box.
// Only kitty's CSI code;mods u edits the draft count, so Ctrl+C is CSI 99;5u.
func (s *ptySession) csiKey(params []byte) bool {
	final := params[len(params)-1]
	if final != 'u' {
		s.keys.escs = 0
		// A left click can move the cursor, though it types nothing.
		if final == 'M' && strings.HasPrefix(string(params), "<0;") {
			s.loseCursor()
		}
		// Focus, device, cursor, mode and SGR mouse reports are the terminal's own.
		if strings.ContainsRune("IOcRntyMm", rune(final)) {
			return false
		}
		// Up with any modifier, though not its release.
		if final == 'A' && !strings.HasSuffix(string(params), ":3A") {
			s.recall()
		}
		s.loseCursor()
		return true
	}
	code, mods, event, ok := kittyKey(string(params[:len(params)-1]))
	if !ok {
		s.keys.escs = 0
		return false // a flags report, CSI ?1u
	}
	if event == kittyRelease {
		return false // the press already counted
	}
	if code == 27 && mods == 0 {
		s.escapeKey()
		return false
	}
	s.keys.escs = 0
	const shift, alt, ctrl = 1, 2, 4
	// A lock or modifier key alone types nothing.
	bare := code >= 57358 && code <= 57360 || code >= 57441 && code <= 57454
	switch {
	case code == 13 && mods == 0, mods == ctrl && code == 'c':
		s.enterOrCancel()
	case mods == ctrl && (code == 'p' || code == 'r' || code == 'y') && s.followed():
		s.chord(rune(code))
	case mods == ctrl && code == 'u':
		s.killLine()
	case mods == ctrl && code == 'w':
		s.wordDelete(false)
	case mods == ctrl && code == 'j' && s.followed():
		s.typed('\n')
	case code == 127 && mods == alt && s.followed():
		s.wordDelete(true)
	case (code == 127 || code == 8) && (mods&^shift == 0 || !s.followed()):
		s.unType()
	case mods&^shift == 0 && code >= 0x20 && code != 0x7f && (code < 0xe000 || code > 0xf8ff):
		// Text sent as a key, under the report-all-keys flag.
		s.typed(rune(code))
	case code == 13 && (mods == shift || mods == alt && s.draft > 0):
		s.typed('\n') // a newline in the draft, not a send
	case !bare:
		s.loseCursor()
	}
	return !bare
}

const kittyRelease, kittyCtrl = 3, 4

// kittyKey reads the code;mods:event of a kitty CSI u key. Caps lock and num lock
// are not chords, so they are dropped from mods.
func kittyKey(params string) (code, mods, event int, ok bool) {
	fields := strings.Split(params, ";")
	code, err := strconv.Atoi(strings.Split(fields[0], ":")[0])
	if err != nil {
		return 0, 0, 0, false
	}
	event = 1
	if len(fields) > 1 {
		m := strings.Split(fields[1], ":")
		if n, err := strconv.Atoi(m[0]); err == nil && n > 0 {
			mods = (n - 1) &^ (64 | 128)
		}
		if len(m) > 1 {
			event, _ = strconv.Atoi(m[1])
		}
	}
	return code, mods, event, true
}

func (s *ptySession) enqueue(p *pendingSend) {
	p.mu.Lock()
	p.msg.Session = s.name
	p.text = withReplyLine(s.seat, p.replyTo, p.text)
	// Read here, before the delivery loop can restamp it (COI-2442).
	text := p.text
	p.mu.Unlock()
	s.mu.Lock()
	// The seat can end between the send resolving it and here (COI-4771).
	if s.finished {
		why := s.neverTaken(p, s.exitCode, s.endedBy, s.lastWords())
		s.mu.Unlock()
		p.setState("failed", why)
		return
	}
	s.pending = append(s.pending, p)
	s.mu.Unlock()
	queued := p.snapshot()
	// Kept before the sender hears queued. The inbox's own save carries the queue.
	if !p.human {
		s.inbox.add(inboxMessage{ID: queued.ID, From: queued.From, Text: text, Received: time.Now().UTC(), SentAt: queued.sentAt()})
	}
	p.setState("queued", "")
	s.nudge()
	s.d.pushSessions()
}

func (s *ptySession) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *ptySession) deliverLoop() {
	defer s.d.guard("delivery")
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-s.wake:
		case <-ticker.C:
		}
		s.deliverNext(time.Now())
		s.sampleState(time.Now())
		s.autoStash(time.Now())
	}
}

// currentState is classify plus the card hold, and keeps the state's start. A held card
// keeps the seat at prompt through a repaint. Caller holds mu.
func (s *ptySession) currentState(now time.Time, lines []string, ready bool, quiet time.Duration) string {
	held := s.screenNow
	s.screenNow = s.reading.detect(s.seat, strings.Join(s.cardLines(lines), "\n"), ready, quiet)
	state := stateOf(s.screenNow, ready)
	if ready && state != statePrompt && s.cardReason() != "" {
		state = statePrompt
		// The hold keeps the reading too, so a repaint does not flicker a native control.
		if stateOf(held, true) == statePrompt {
			s.screenNow = held
		}
	}
	if ready && s.kind != kindTerminal {
		state = s.progStatus.over(state, quiet)
	}
	if s.stateNow != state {
		s.stateNow, s.stateSince = state, now
		if state == stateStarting && !s.started.IsZero() {
			s.stateSince = s.started
		}
	}
	return state
}

// sampleState follows the state between views, so a flip is known when it happens and
// is pushed to clients that would otherwise poll for it.
func (s *ptySession) sampleState(now time.Time) {
	s.mu.Lock()
	if s.scr == nil {
		s.mu.Unlock()
		return
	}
	before, screenBefore := s.stateNow, s.screenNow
	lines := s.scr.text()
	s.currentState(now, lines, s.ready(now), now.Sub(s.lastOutput))
	flipped := before != "" && (s.stateNow != before || s.screenNow != screenBefore)
	flipped = s.observeScreen(lines, now) || flipped
	menuFrames := s.readMenuLocked(lines)
	if drafted := s.unsentDraft() != draftNone; drafted != s.draftShown {
		s.draftShown, flipped = drafted, true
	}
	s.noteDraftLocked(now)
	unsaved := s.draftUnsavedLocked(now)
	s.mu.Unlock()
	if unsaved {
		s.saveMail()
	}
	if s.d != nil {
		s.d.pushMenus(menuFrames)
	}
	if flipped && s.d != nil {
		s.d.pushSessions()
	}
}

// pasteSeats were watched turning bracketed paste on at a live prompt, so for
// them a quiet screen is not ready. See docs/aterm-daemon.md.
var pasteSeats = map[string]bool{"codex": true, "goose": true}

// promptMarks is text a harness paints once its prompt takes input. opencode and
// claude drop a paste until then, though paste is on. See docs/aterm-daemon.md.
var promptMarks = map[string][]byte{"opencode": []byte("Ask anything"), "claude": []byte(`Try "`)}

// promptScreens is a seat's drawn input box, which also counts as its mark. Claude paints
// `Try "` only some launches, and text typed before its box lands unsent (COI-3966).
var promptScreens = map[string]*regexp.Regexp{"claude": claudeIdle}

// promptSettle is the beat after the mark, so the input is mounted.
const promptSettle = 250 * time.Millisecond

// promptWait is how long a seat waits for its mark before trying anyway, for a version
// that words it differently or a session adopted long after it. A var, for tests.
var promptWait = 20 * time.Second

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// startupDialogReport is how long a startup dialog may stay up before senders are told
// it, instead of hearing the seat is still starting (COI-3343). A var, for tests.
var startupDialogReport = 15 * time.Second

// pastStartupDialog is false after a dialog that came before the prompt, until the mark
// shows or promptWait passes with it gone, so text never lands as it clears (COI-3343).
func (s *ptySession) pastStartupDialog(now time.Time) bool {
	if _, marked := promptMarks[s.seat]; !marked || !s.startupCard || !s.promptSeen.IsZero() {
		return true
	}
	return !s.cardUp && !s.cardLost.IsZero() && now.Sub(s.cardLost) > promptWait
}

// ready is whether the program can take a message yet. Caller holds mu.
func (s *ptySession) ready(now time.Time) bool {
	age := now.Sub(s.started)
	if _, marked := promptMarks[s.seat]; marked {
		if s.promptSeen.IsZero() {
			if _, drawn := promptScreens[s.seat]; drawn {
				// The clock starts once the harness itself turns paste on, since a
				// launcher's cooked terminal turns Enter into a newline (COI-3966).
				return s.pasteSeen && now.Sub(later(s.started, s.pasteSince)) > promptWait
			}
			return age > promptWait
		}
		return now.Sub(s.promptSeen) > promptSettle
	}
	if s.pasteSeen {
		return age > 1500*time.Millisecond
	}
	return !pasteSeats[s.seat] && age > 30*time.Second && now.Sub(s.lastOutput) > 2*time.Second
}

// holdReason is why a person at the keyboard outranks a message. An unsent draft holds
// it for as long as the draft is there. Caller holds mu.
func (s *ptySession) holdReason(now time.Time) string {
	if !s.lastInput.IsZero() && now.Sub(s.lastInput) < typingHold {
		return "someone is typing in " + s.name
	}
	return s.draftHold()
}

// draftHold is why the box cannot take a message whoever sends it. Caller holds mu.
func (s *ptySession) draftHold() string {
	if s.unsentDraft() == draftText {
		if s.keys.kept {
			return s.name + " may still hold text an Enter did not send, until its box is empty"
		}
		if s.keys.recalled {
			return s.name + " may hold a recalled line, until Enter or Ctrl+C there"
		}
		return s.name + " has an unsent draft"
	}
	return s.shellHold()
}

// cardReason is why a message waits behind a permission or choice card, since the Enter
// that submits it would answer the card. Caller holds mu.
func (s *ptySession) cardReason() string {
	if s.scr == nil {
		return ""
	}
	// A card that left less than cardGrace ago may be mid-repaint, not closed.
	recent := !s.cardLost.IsZero() && time.Since(s.cardLost) < cardGrace
	if s.cardUp || recent || showsCard(s.seat, strings.Join(s.cardLines(s.scr.text()), "\n")) {
		return s.name + " is held at a prompt card"
	}
	return ""
}

// deliveryTrace is what the daemon believed when it typed, for the log. A seat whose
// message sat unsubmitted can then be read back (COI-3404). Caller holds mu.
func (s *ptySession) deliveryTrace(now time.Time) string {
	return fmt.Sprintf("age %s, prompt seen %t, startup card %t, card up %t, parked %t, pending %d",
		now.Sub(s.started).Round(time.Second), !s.promptSeen.IsZero(), s.startupCard, s.cardUp, s.parked != nil, len(s.pending))
}

// sendHold is why p cannot be typed now. A composer send is the operator's own, so
// their typing does not stop it, but a draft in the box does. Caller holds mu.
func (s *ptySession) sendHold(p *pendingSend, now time.Time) string {
	hold := ""
	if p.human {
		hold = s.draftHold()
	} else {
		hold = s.holdReason(now)
	}
	if hold == "" {
		hold = s.cardReason()
	}
	return hold
}

// holdFollowers gives the messages queued behind a held one the same reason, so every
// sender hears held rather than a queue position that never moves (COI-2653).
func (s *ptySession) holdFollowers(reason string) {
	s.mu.Lock()
	var rest []*pendingSend
	if len(s.pending) > 1 {
		rest = append(rest, s.pending[1:]...)
	}
	s.mu.Unlock()
	for _, p := range rest {
		p.setState("held", reason)
	}
}

func (s *ptySession) deliverNext(now time.Time) {
	s.mu.Lock()
	if s.released {
		// The next daemon holds the mail now, and a write here could only fail.
		s.mu.Unlock()
		return
	}
	if s.parked != nil {
		s.mu.Unlock()
		s.settleParked(now)
		s.holdBehindParked()
		return
	}
	if len(s.pending) == 0 {
		s.mu.Unlock()
		return
	}
	next := s.pending[0]
	ready := s.ready(now) && s.pastStartupDialog(now)
	hold := s.sendHold(next, now)
	paste := s.paste
	stuck := s.startupCard && s.cardUp && now.Sub(s.started) > startupDialogReport
	s.mu.Unlock()
	switch {
	case !ready && stuck:
		reason := s.name + " is stopped at a startup dialog. Nothing was typed. Answer it or relaunch."
		next.setState("held", reason)
		s.holdFollowers(reason)
		return
	case !ready:
		next.setState("queued", s.name+" is still starting")
		return
	case hold != "":
		next.setState("held", hold)
		s.holdFollowers(hold)
		return
	}
	s.deliverMu.Lock()
	s.mu.Lock()
	if s.released {
		s.mu.Unlock()
		s.deliverMu.Unlock()
		return
	}
	// A drop may have taken it while this waited for the lock.
	if !slices.Contains(s.pending, next) {
		s.mu.Unlock()
		s.deliverMu.Unlock()
		return
	}
	// Kai may have started typing, or a card come up, while this waited for the lock.
	if hold = s.sendHold(next, time.Now()); hold != "" {
		s.mu.Unlock()
		s.deliverMu.Unlock()
		next.setState("held", hold)
		s.holdFollowers(hold)
		return
	}
	s.sending = next
	typing := &delivery{s: s, base: s.edits}
	trace := s.deliveryTrace(now)
	s.mu.Unlock()
	if !next.direct {
		s.noteInput(false)
	}
	if next.human {
		s.noteTyped(next, time.Now())
	} else {
		next.restamp(time.Now())
		s.noteEcho(next.text)
	}
	s.saveMail()
	defer s.saveMail()
	typed := time.Now()
	err := s.typeSend(typing, next, paste)
	s.d.logf("delivery to %s: %s, took %s, result %v", s.name, trace, time.Since(typed).Round(time.Millisecond), err)
	s.mu.Lock()
	if s.released {
		// A stop cut the write. The kept mail marks it, so the next daemon reports it.
		s.mu.Unlock()
		s.deliverMu.Unlock()
		return
	}
	s.sending = nil
	if errors.Is(err, errNotTyped) {
		s.mu.Unlock()
		s.deliverMu.Unlock()
		reason := "someone is typing in " + s.name
		next.setState("held", reason)
		s.holdFollowers(reason)
		return
	}
	if len(s.pending) > 0 && s.pending[0] == next {
		s.pending = s.pending[1:]
	}
	s.mu.Unlock()
	s.deliverMu.Unlock()
	next.note = typing.note
	var parkedAt *parkedError
	if errors.As(err, &parkedAt) {
		s.park(next, parkedAt.before, typing.base)
		return
	}
	s.noteLeftover(next.text, err)
	if errors.Is(err, errNotSubmitted) || errors.Is(err, errNotSeen) || errors.Is(err, errTypedOver) {
		next.markTyped()
		next.setState("failed", s.name+": "+err.Error())
		return
	}
	if err != nil {
		next.setState("failed", "writing to "+s.name+": "+err.Error())
		return
	}
	if next.direct {
		s.noteInput(true)
	}
	next.setState("delivered", next.note)
	s.d.pushSessions()
}

// inject types a message and submits it. Without bracketed paste a newline
// would submit early, so the lines join.
func (s *ptySession) inject(t *delivery, text string, paste bool) error {
	body := strings.Join(strings.Split(text, "\n"), " ")
	if paste {
		body = "\x1b[200~" + text + "\x1b[201~"
	}
	if err := t.put([]byte(body)); err != nil {
		return err
	}
	time.Sleep(submitDelay)
	// A card can open as the paste lands, and Enter would answer it (COI-2653).
	if err := s.awaitNoCard(); err != nil {
		return err
	}
	return t.enter()
}

// status reads the session as it stands, under the lock and without touching it.
func (s *ptySession) status(lines int) sessionStatus { return s.statusAs(lines, nil) }

// statusAs is status with its screen rows passed through show, all of them and before the
// cut to lines, so a value whose start is above the cut is still seen whole.
func (s *ptySession) statusAs(lines int, show func([]string) []string) sessionStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ready := s.ready(now)
	quiet := now.Sub(s.lastOutput)
	var text []string
	var rows, cols int
	if s.scr != nil {
		text, rows, cols = s.scr.text(), s.scr.rows, s.scr.cols
	}
	input := -1
	if !s.lastInput.IsZero() {
		input = int(now.Sub(s.lastInput) / time.Second)
	}
	state := s.currentState(now, text, ready, quiet)
	if show != nil {
		text = show(text)
	}
	return sessionStatus{
		Name: s.name, State: state, TUI: s.screenNow, Ready: ready,
		QuietSeconds: int(quiet / time.Second), InputSeconds: input,
		Drafted: s.unsentDraft() != draftNone, Pending: len(s.pending), Clients: len(s.clients),
		Rows: rows, Cols: cols, Prompt: promptLines(s.seat, s.cardLines(text)), Screen: tailLines(text, lines),
		Reported: s.progStatus.view(),
	}
}

// limitNow is the usage limit a client sees: what the harness's record said, or a
// limit menu while the seat sits on one. Caller holds mu.
func (s *ptySession) limitNow(now time.Time, state string, lines []string) *limitView {
	if view := s.limit.view(now); view != nil || state != statePrompt {
		return view
	}
	return usageLimitsFor(s.seat).fromScreen(lines, s.stateSince).view(now)
}

func (s *ptySession) view() sessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ready := s.ready(now)
	quiet := now.Sub(s.lastOutput)
	var lines []string
	if s.scr != nil {
		lines = s.scr.text()
	}
	state := s.currentState(now, lines, ready, quiet)
	inState := int(now.Sub(s.stateSince) / time.Second)
	var repliedAt *time.Time
	if !s.lastReplyAt.IsZero() {
		at := s.lastReplyAt.UTC()
		repliedAt = &at
	}
	var activityAt *time.Time
	if s.activity != "" {
		at := s.activityAt.UTC()
		activityAt = &at
	}
	var background *int
	if count, known := backgroundCount(s.seat, lines); known {
		background = &count
	}
	stateSince, quietSince := s.stateSince.UTC(), s.lastOutput.UTC()
	return sessionView{
		Background:   background,
		StateSince:   &stateSince,
		QuietSince:   &quietSince,
		Origin:       s.origin,
		State:        state,
		TUI:          s.screenNow,
		StateSeconds: &inState,
		QuietSeconds: int(quiet / time.Second),
		Name:         s.name,
		Role:         s.role,
		Identity:     s.identity,
		Seat:         s.seat,
		PID:          s.pid,
		Started:      s.started.UTC(),
		Clients:      len(s.clients),
		Paste:        s.paste,
		Ready:        ready,
		Drafted:      s.unsentDraft() != draftNone,
		Pending:      len(s.pending),
		PendingFrom:  s.pendingSenders(),
		Degraded:     append([]string(nil), s.degraded...),
		Context:      s.context,
		Limit:        s.limitNow(now, state, lines),
		AutoResume:   s.autoResume,
		LastReply:    s.lastReply,
		LastReplyAt:  repliedAt,
		Ref:          sessionRef(s.name, s.started),
		Activity:     s.activity,
		ActivityAt:   activityAt,
		Notices:      s.notices.view(),
		Harness:      s.settings.view(),
		Reported:     s.progStatus.view(),
	}
}

// terminalView is the session as a terminal listing shows it.
func (s *ptySession) terminalView() terminalView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return terminalView{Name: s.name, PID: s.pid, Started: s.started.UTC(), Clients: len(s.clients), Cwd: s.cwd, Label: s.label}
}

// pendingSenders is who sent the queued messages, once each, so a restart can name
// whom to ask again (COI-3615). Caller holds mu.
func (s *ptySession) pendingSenders() []string {
	var from []string
	for _, one := range s.pending {
		if one.msg.From != "" && !slices.Contains(from, one.msg.From) {
			from = append(from, one.msg.From)
		}
	}
	return from
}
