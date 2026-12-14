package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseDueReadsADelayAUTCTimeAndAFullTime(t *testing.T) {
	now := time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC)
	for text, want := range map[string]time.Time{
		"15m":                       now.Add(15 * time.Minute),
		"17:31Z":                    time.Date(2026, 12, 14, 17, 31, 0, 0, time.UTC),
		"2026-12-15T01:02Z":         time.Date(2026, 12, 15, 1, 2, 0, 0, time.UTC),
		"2026-12-14T09:30:00-08:00": time.Date(2026, 12, 14, 17, 30, 0, 0, time.UTC),
		// Twelve hours or more behind is read as tomorrow's.
		"00:30Z": time.Date(2026, 12, 15, 0, 30, 0, 0, time.UTC),
	} {
		if got, err := parseDue(now, text); err != nil || !got.Equal(want) {
			t.Errorf("parseDue(%q) = %s, %v, want %s", text, got, err, want)
		}
	}
	// A time just passed is a missed window, never silently tomorrow's.
	for _, text := range []string{"12:59Z", "13:00Z", "2026-12-14T12:00:00Z", "-5m", "0s", "soon", "17:31"} {
		if got, err := parseDue(now, text); err == nil {
			t.Errorf("parseDue(%q) = %s, want a refusal", text, got)
		}
	}
}

func TestTimersSurviveOnDiskAndAnUnreadableFileIsSetAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), timersFile)
	var first timerStore
	if err := first.load(path); err != nil {
		t.Fatalf("load: %v", err)
	}
	due := time.Date(2026, 12, 14, 17, 31, 0, 0, time.UTC)
	if err := first.add(seatTimer{ID: "timer-aa", Prompt: "merge", Due: due, Conversation: "c-1"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	var second timerStore
	if err := second.load(path); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := second.snapshot(); len(got) != 1 || got[0].Prompt != "merge" || !got[0].Due.Equal(due) {
		t.Fatalf("after a restart the store holds %+v", got)
	}
	if err := os.WriteFile(path, []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	var third timerStore
	if err := third.load(path); err == nil || third.count() != 0 {
		t.Fatalf("an unreadable file loaded as %d timers, %v", third.count(), err)
	}
	if kept, err := os.ReadFile(path + ".unreadable"); err != nil || string(kept) != "{half" {
		t.Fatalf("the unreadable file was not kept: %q, %v", kept, err)
	}
}

// capturingClaude keeps every byte typed into it in file. It draws no input box, so a
// delivery counts after boxGrace, as with the other fakes that echo no transcript.
func capturingClaude(file string) string {
	return `stty raw -echo; printf 'Try "x"\r\033[2K\033[?2004h'; cat > ` + file
}

// COI-4886: a timer armed before a reload fires into the relaunched seat.
func TestATimerFiresIntoTheSeatAfterAReload(t *testing.T) {
	const conversation = "11111111-2222-4333-8444-555555555555"
	const name = "eng-platform-beetle-ox"
	grace := boxGrace
	boxGrace = 300 * time.Millisecond
	t.Cleanup(func() { boxGrace = grace })
	typed := filepath.Join(t.TempDir(), "typed")
	d, c, _ := reloadRig(t, idleClaude, idleClaude, conversation)
	relaunch := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, relaunch, "welcome")
	d.reopen = func(ledgerEntry) error {
		_, err := relaunch.request(frame{
			Type: "spawn", Session: name, Role: "eng-platform", Identity: "Beetle-Ox", Seat: "claude",
			Argv: []string{"/bin/sh", "-c", capturingClaude(typed), "sh", "--resume", conversation},
			Env:  os.Environ(), Cwd: t.TempDir(), Rows: 24, Cols: 80,
		})
		return err
	}
	tuiEventually(t, d, name, stateIdle)
	before := d.session(name)
	before.mu.Lock()
	before.conversation = conversation
	before.mu.Unlock()

	due := time.Now().Add(time.Hour)
	added, err := c.request(frame{Type: "timer_add", Token: before.token, Body: "merge eco-ops#165", Due: &due})
	if err != nil || len(added.Timers) != 1 {
		t.Fatalf("timer_add = %+v, %v", added, err)
	}
	if views := d.views(); len(views[0].Timers) != 1 || views[0].Timers[0].Note != "merge eco-ops#165" {
		t.Fatalf("the seat's listing shows %+v", views[0].Timers)
	}
	if _, err := c.request(frame{Type: "reload", Target: name}); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if after := d.session(name); after == before || after.token == before.token {
		t.Fatal("the seat was not relaunched")
	}
	if views := d.views(); len(views[0].Timers) != 1 {
		t.Fatalf("after the reload the listing shows %+v", views[0].Timers)
	}
	d.fireTimers(time.Now())
	if d.session(name).view().Pending != 0 {
		t.Fatal("a timer was sent before it was due")
	}
	d.logf = t.Logf
	d.fireTimers(due.Add(time.Second))
	// A second tick while it is on its way must not send it again.
	d.fireTimers(due.Add(2 * time.Second))
	waitFor(t, "the delivered timer to be forgotten", 15*time.Second, func() bool { return d.timers.count() == 0 })
	var got []byte
	waitFor(t, "the prompt in the relaunched seat", 5*time.Second, func() bool {
		got, _ = os.ReadFile(typed)
		return bytes.Contains(got, []byte("merge eco-ops#165"))
	})
	if stamp := "[from treehouse " + added.Timers[0].ID + ", sent "; bytes.Count(got, []byte(stamp)) != 1 {
		t.Fatalf("want one %s, the seat read %q", stamp, got)
	}
}

// Through the verb and the daemon's own ticker: arm, list, refuse another seat's
// cancel, fire, and a drop that cancels a queued one.
func TestTheTimerVerbArmsListsAndFires(t *testing.T) {
	every := timerEvery
	timerEvery = 50 * time.Millisecond
	t.Cleanup(func() { timerEvery = every })
	t.Setenv(stateDirEnv, filepath.Join(t.TempDir(), "sessions"))
	testDaemon(t)
	other := dialTest(t)
	other.spawn("frontend-eng-imp-dragonfly", "frontend-eng", "Imp-Dragonfly", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	seat := dialTest(t)
	typed := filepath.Join(t.TempDir(), "typed")
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox",
		`echo TOKEN=$ATERM_SESSION_TOKEN; `+capturingClaude(typed))
	t.Setenv(sessionTokenEnv, seat.token())

	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		command := newTimerCommand()
		command.Writer = &out
		err := command.Run(context.Background(), append([]string{"timer"}, args...))
		return out.String(), err
	}
	armed, err := run("add", "1h", "check", "the", "gate")
	if err != nil || !strings.HasPrefix(armed, timerIDPrefix) {
		t.Fatalf("add = %q, %v", armed, err)
	}
	id, _, _ := strings.Cut(armed, " ")
	listed, err := run("list")
	if err != nil || !strings.Contains(listed, id) || !strings.Contains(listed, "check the gate") {
		t.Fatalf("list = %q, %v", listed, err)
	}
	mine := os.Getenv(sessionTokenEnv)
	t.Setenv(sessionTokenEnv, other.token())
	if _, err := run("cancel", id); err == nil || !strings.Contains(err.Error(), "belongs to") {
		t.Fatalf("another seat's cancel = %v, want a refusal", err)
	}
	t.Setenv(sessionTokenEnv, mine)
	if _, err := run("cancel", id); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if listed, _ := run("list"); !strings.Contains(listed, "no pending timer") {
		t.Fatalf("after cancel list = %q", listed)
	}

	if _, err := run("add", "200ms", "zzz", "fire"); err != nil {
		t.Fatalf("add: %v", err)
	}
	waitFor(t, "the fired timer in the seat", 15*time.Second, func() bool {
		got, _ := os.ReadFile(typed)
		return bytes.Contains(got, []byte("[from treehouse "+timerIDPrefix)) && bytes.Contains(got, []byte("zzz fire"))
	})
	waitFor(t, "the delivered timer to be forgotten", 15*time.Second, func() bool {
		listed, err := run("list")
		return err == nil && strings.Contains(listed, "no pending timer")
	})
}

// A timer whose seat is gone stays armed, tells Kai once, and never goes to the
// seat that next takes the identity.
func TestAnOverdueTimerWaitsForItsOwnConversationAndAlertsOnce(t *testing.T) {
	var logged []string
	d := newDaemon(func(format string, args ...any) { logged = append(logged, format) })
	twin := &ptySession{name: "eng-platform-beetle-ox", role: "eng-platform", identity: "Beetle-Ox", seat: "claude",
		conversation: "c-other", started: time.Now()}
	d.sessions[twin.name] = twin
	now := time.Now()
	armed := seatTimer{ID: "timer-aa", Prompt: "merge", Due: now.Add(-time.Hour), Role: "eng-platform",
		Identity: "Beetle-Ox", Seat: "claude", Session: twin.name, Started: now.Add(-2 * time.Hour), Conversation: "c-1"}
	if err := d.timers.add(armed); err != nil {
		t.Fatal(err)
	}
	d.fireTimers(now)
	d.fireTimers(now.Add(time.Minute))
	got := d.timers.snapshot()
	if len(got) != 1 || !got[0].Alerted || len(twin.pending) != 0 {
		t.Fatalf("timers %+v, %d sent to the twin", got, len(twin.pending))
	}
	alerts := 0
	for _, line := range logged {
		if strings.Contains(line, "is overdue") {
			alerts++
		}
	}
	if alerts != 1 {
		t.Fatalf("Kai was told %d times", alerts)
	}
	unnamed := armed
	unnamed.Conversation = ""
	if !unnamed.follows(twin) {
		t.Fatal("a seat with no known conversation is matched by role, identity and harness")
	}
	d.fireTimers(now.Add(timerDrop))
	if d.timers.count() != 0 {
		t.Fatal("a timer no seat takes is kept forever")
	}
}

// A queued timer is in the seat's kept mail too, so a restored one is tracked rather
// than sent twice, and a drop or a cancel takes it out of both places.
func TestARestoredOrDroppedTimerMessageIsNotSentAgain(t *testing.T) {
	d := newDaemon(t.Logf)
	if err := d.timers.add(seatTimer{ID: "timer-aa", Prompt: "merge", Due: time.Now()}); err != nil {
		t.Fatal(err)
	}
	p := d.restoreSend(savedSend{Msg: peerMessage{ID: "timer-aa", State: "queued"}})
	if !d.timers.busy("timer-aa", time.Now()) {
		t.Fatal("a restored timer message is not tracked")
	}
	p.setState("failed", "the seat ended")
	now := time.Now()
	if !d.timers.busy("timer-aa", now) || d.timers.busy("timer-aa", now.Add(timerRetry)) {
		t.Fatal("a failed delivery is retried after timerRetry, not at once")
	}
	d.timerDone("timer-aa")
	if d.timers.count() != 0 {
		t.Fatal("a dropped timer stayed armed")
	}
}

func TestAPendingTimerKeepsTheIdleDaemonUp(t *testing.T) {
	d := newDaemon(t.Logf)
	d.lastActive = time.Now().Add(-time.Hour)
	if err := d.timers.add(seatTimer{ID: "timer-aa", Due: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(testHoldDir(t), "d.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		d.watchIdle(listener, time.Millisecond)
	}()
	select {
	case <-closed:
		t.Fatal("the daemon exited with a timer pending")
	case <-time.After(2500 * time.Millisecond):
	}
	d.timerDone("timer-aa")
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the daemon never exited once the timer was gone")
	}
}

// A due timer held behind a draft is queued like any message, so both `drop` and
// `cancel` have to end it for good.
func TestDroppingOrCancellingAQueuedTimerEndsIt(t *testing.T) {
	every := timerEvery
	timerEvery = 50 * time.Millisecond
	t.Cleanup(func() { timerEvery = every })
	t.Setenv(stateDirEnv, filepath.Join(t.TempDir(), "sessions"))
	testDaemon(t)
	seat := dialTest(t)
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox",
		`echo TOKEN=$ATERM_SESSION_TOKEN; `+capturingClaude(filepath.Join(t.TempDir(), "typed")))
	token := seat.token()
	// Unsent text in the box holds every delivery.
	if err := seat.c.write(frame{Type: "input", Session: "eng-platform-beetle-ox", Data: []byte("draft")}); err != nil {
		t.Fatal(err)
	}
	control := dialTest(t)
	ask := func(message frame) frame {
		t.Helper()
		reply, err := control.c.request(message)
		if err != nil {
			t.Fatalf("%s: %v", message.Type, err)
		}
		return reply
	}
	pending := func() (queued, timers int) {
		for _, view := range ask(frame{Type: "list"}).Sessions {
			return view.Pending, len(view.Timers)
		}
		return 0, 0
	}
	arm := func() string {
		t.Helper()
		due := time.Now().Add(100 * time.Millisecond)
		added := ask(frame{Type: "timer_add", Token: token, Body: "merge", Due: &due})
		waitFor(t, "the due timer queued behind the draft", 10*time.Second, func() bool {
			queued, _ := pending()
			return queued == 1
		})
		return added.Timers[0].ID
	}
	for name, end := range map[string]func(id string) frame{
		"drop":   func(string) frame { return frame{Type: "drop", Target: "eng-platform-beetle-ox"} },
		"cancel": func(id string) frame { return frame{Type: "timer_cancel", Target: id} },
	} {
		ask(end(arm()))
		// Several ticks, any of which would send a timer that survived.
		time.Sleep(10 * timerEvery)
		if queued, timers := pending(); queued != 0 || timers != 0 {
			t.Fatalf("after %s: %d queued, %d timers", name, queued, timers)
		}
	}
}
