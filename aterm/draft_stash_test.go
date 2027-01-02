package main

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

const (
	fakeStashBoxCommand  = "fake-stash-box"
	fakeDraftsAskCommand = "fake-drafts-ask"
	// testCloseHoldEnv shortens closeTypingHold in a daemon a test starts.
	testCloseHoldEnv = "ATERM_TEST_CLOSE_HOLD"
)

// runFakeDraftsAsk is a seat's process reading the stash, which the daemon must refuse.
func runFakeDraftsAsk() {
	c, err := dialDaemon(false)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer c.Close()
	reply, err := c.request(frame{Type: "drafts"})
	fmt.Println(reply.Type, err)
}

// leftoverRow is spinner text a damaged screen left in a box on 2026-12-20, not typing.
const leftoverRow = "           52s · ↓ 4.7k t kens · thought for 1s)"

// runFakeStashBox is a claude box that holds lines, folds a long paste, kills a line
// on Ctrl+U and draws again on a resize. phantom draws leftoverRow until that resize.
func runFakeStashBox(phantom bool) {
	var mu sync.Mutex
	var input []rune
	var paste []rune
	var folded []string
	shell, inPaste := false, false
	draw := func() {
		rule := "\x1b[38;5;174m" + strings.Repeat("─", 60) + "\x1b[39m"
		mark := promptMark
		if shell {
			mark = shellMark
		}
		body := strings.ReplaceAll(string(input), "\n", "\r\n  ")
		hint := ""
		if phantom {
			body = leftoverRow
		} else if body == "" {
			hint = "\x1b[2mTry \"how do I log an error?\"\x1b[22m"
		}
		fmt.Printf("\x1b[2J\x1b[H%s\r\n%s %s\x1b7%s\r\n%s\r\n  auto mode on\r\n\x1b8", rule, mark, body, hint, rule)
	}
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	go func() {
		for range resized {
			mu.Lock()
			phantom = false
			draw()
			mu.Unlock()
		}
	}()
	fmt.Print("Try \"\r\x1b[2K\x1b[?2004h")
	draw()
	reader := bufio.NewReader(os.Stdin)
	for {
		r, _, err := reader.ReadRune()
		if err != nil {
			return
		}
		mu.Lock()
		switch {
		case r == 0x1b:
			var seq []rune
			for len(seq) < 5 {
				next, _, err := reader.ReadRune()
				if err != nil {
					mu.Unlock()
					return
				}
				seq = append(seq, next)
				if next == '~' {
					break
				}
			}
			switch string(seq) {
			case "[200~":
				inPaste, paste = true, nil
			case "[201~":
				inPaste = false
				text := strings.ReplaceAll(string(paste), "\r", "\n")
				if lines := strings.Count(text, "\n"); lines >= 3 {
					folded = append(folded, text)
					text = fmt.Sprintf("[Pasted text #%d +%d lines]", len(folded), lines)
				}
				input = append(input, []rune(text)...)
				draw()
			}
		case inPaste:
			paste = append(paste, r)
		case r == '\r':
			sent := string(input)
			input = nil
			draw()
			fmt.Printf("SUBMITTED %s\r\n", strings.ReplaceAll(sent, "\n", "\\n"))
			draw()
		case r == '!' && len(input) == 0:
			shell = true
			draw()
		case r == 0x15:
			switch text := string(input); {
			case strings.HasSuffix(text, "\n"):
				input = input[:len(input)-1]
			default:
				input = []rune(text[:strings.LastIndex(text, "\n")+1])
			}
			draw()
		case r == 0x7f:
			if len(input) == 0 {
				shell = false
			} else {
				input = input[:len(input)-1]
			}
			draw()
		case r >= 0x20 && utf8.ValidRune(r):
			input = append(input, r)
			draw()
		}
		mu.Unlock()
	}
}

// stashRig is a director, a peer and one fake claude seat the operator types into.
type stashRig struct {
	t              *testing.T
	ops            *testClient
	seat           *testClient
	director, peer string
}

const stashSeat = "eng-junior-beetle-ox"

func shortStash(t *testing.T) {
	t.Helper()
	old := []time.Duration{draftGone, draftRetry, redrawQuiet, redrawWait, redrawMax, repaintGap, closeTypingHold}
	draftGone, draftRetry, redrawQuiet, redrawWait = 300*time.Millisecond, 500*time.Millisecond, 30*time.Millisecond, 300*time.Millisecond
	redrawMax, repaintGap, closeTypingHold = time.Second, 30*time.Millisecond, 700*time.Millisecond
	t.Cleanup(func() {
		draftGone, draftRetry, redrawQuiet, redrawWait, redrawMax, repaintGap, closeTypingHold = old[0], old[1], old[2], old[3], old[4], old[5], old[6]
	})
}

func newStashRig(t *testing.T, after time.Duration, mode string) *stashRig {
	t.Helper()
	shortStash(t)
	t.Setenv(sessionTokenEnv, "")
	// The stash sits beside the ledger, which every test daemon would otherwise share.
	t.Setenv(stateDirEnv, filepath.Join(t.TempDir(), "sessions"))
	testDaemonWith(t, daemonOptions{DraftStashAfter: after})
	rig := &stashRig{t: t, ops: dialTest(t)}
	for _, who := range []struct {
		name, role string
		token      *string
	}{{"prod-director-griffin", "prod-director", &rig.director}, {"eng-platform-beetle", "eng-platform", &rig.peer}} {
		client := dialTest(t)
		client.spawn(who.name, who.role, "Someone", `echo TOKEN=$ATERM_SESSION_TOKEN; exec cat`)
		*who.token = client.token()
	}
	rig.seat = dialTest(t)
	_, err := rig.seat.c.request(frame{
		Type: "spawn", Session: stashSeat, Role: "eng-junior", Identity: "Beetle-Ox", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", fmt.Sprintf("stty raw -echo; exec %s %s %s", os.Args[0], fakeStashBoxCommand, mode)},
		Env:  os.Environ(), Cwd: "/", Rows: 24, Cols: 100,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	rig.seat.until("auto mode on")
	return rig
}

func (r *stashRig) types(text string) {
	r.t.Helper()
	if err := r.seat.c.write(frame{Type: "input", Session: stashSeat, Data: []byte(text)}); err != nil {
		r.t.Fatalf("type: %v", err)
	}
}

func (r *stashRig) view() sessionView {
	r.t.Helper()
	reply, err := r.ops.c.request(frame{Type: "list"})
	if err != nil {
		r.t.Fatalf("list: %v", err)
	}
	for _, view := range reply.Sessions {
		if view.Name == stashSeat {
			return view
		}
	}
	r.t.Fatal("the seat is gone")
	return sessionView{}
}

func (r *stashRig) drafted(want bool) {
	r.t.Helper()
	waitFor(r.t, fmt.Sprintf("operator_drafting %v", want), 10*time.Second, func() bool { return r.view().Drafted == want })
}

func (r *stashRig) drafts() []stashedDraft {
	r.t.Helper()
	reply, err := r.ops.c.request(frame{Type: "drafts"})
	if err != nil || reply.Drafts == nil {
		r.t.Fatalf("drafts = %+v %v", reply, err)
	}
	return *reply.Drafts
}

// stash is a draft_stash by token, the operator's when empty, once nobody is typing.
func (r *stashRig) stash(token string) (frame, error) {
	r.t.Helper()
	time.Sleep(closeTypingHold)
	if token != "" {
		if _, err := r.ops.c.request(frame{Type: "list", Token: token}); err != nil {
			r.t.Fatalf("list as the caller: %v", err)
		}
	}
	return r.ops.c.request(frame{Type: "draft_stash", ID: randomID(4), Token: token, Target: stashSeat})
}

// ask is an operator frame naming one stashed draft.
func (r *stashRig) ask(kind, id string) (frame, error) {
	r.t.Helper()
	return r.ops.c.request(frame{Type: kind, ID: randomID(4), DraftID: id})
}

func TestADirectorStashesADraftAndTheQueuedMessageDelivers(t *testing.T) {
	rig := newStashRig(t, time.Hour, "clean")
	rig.types("half a thought")
	rig.drafted(true)
	if state := sendAs(t, rig.peer, stashSeat, "ping"); state.State != "held" || !strings.Contains(state.Reason, "unsent draft") {
		t.Fatalf("state = %s %q, want held behind the draft", state.State, state.Reason)
	}
	reply, err := rig.stash(rig.director)
	if err != nil || reply.Type != "draft_stashed" || reply.Session != stashSeat || reply.DraftID == "" {
		t.Fatalf("stash = %+v %v", reply, err)
	}
	if strings.Contains(reply.Text, "thought") {
		t.Fatalf("a seat was told the words: %q", reply.Text)
	}
	rig.seat.until("ping\r\n")
	if !strings.Contains(rig.seat.output.String(), "SUBMITTED [from eng-platform") || strings.Contains(rig.seat.output.String(), "SUBMITTED half") {
		t.Fatalf("the message went in wrong:\n%q", rig.seat.output.String())
	}
	drafts := rig.drafts()
	if len(drafts) != 1 || drafts[0].Text != "half a thought" || drafts[0].By != "prod-director-griffin" ||
		drafts[0].Session != stashSeat || drafts[0].TypedAt.IsZero() || drafts[0].Host == "" {
		t.Fatalf("drafts = %+v", drafts)
	}
	path := filepath.Join(filepath.Dir(ledgerDir()), draftsFile)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("stash file = %v %v, want mode 0600", info, err)
	}
	var kept draftStore
	if err := kept.load(path); err != nil || len(kept.newestFirst()) != 1 {
		t.Fatalf("the stash did not persist: %v", err)
	}
}

func TestAnUntouchedDraftIsStashedOnItsOwn(t *testing.T) {
	rig := newStashRig(t, 2*time.Second, "clean")
	rig.types("left behind")
	rig.drafted(true)
	sendAs(t, rig.peer, stashSeat, "ping")
	rig.seat.until("ping\r\n")
	drafts := rig.drafts()
	if len(drafts) != 1 || drafts[0].By != draftByAuto || drafts[0].Text != "left behind" || drafts[0].Seen {
		t.Fatalf("drafts = %+v", drafts)
	}
	rig.drafted(false)
	if _, err := rig.ask("draft_seen", drafts[0].ID); err != nil || !rig.drafts()[0].Seen {
		t.Fatalf("draft_seen: %v", err)
	}
}

func TestAnyOtherSeatStashesOnlyAnOldDraft(t *testing.T) {
	rig := newStashRig(t, 4*time.Second, "clean")
	// Automatic stashing is held off, so the seat's own call is what moves it.
	rig.types("still thinking")
	rig.drafted(true)
	if _, err := rig.stash(rig.peer); err == nil || !strings.Contains(err.Error(), "coordinator or director at any age") {
		t.Fatalf("a peer's stash of a fresh draft = %v", err)
	}
	if !rig.view().Drafted {
		t.Fatal("a refused stash touched the draft")
	}
}

func TestSomeoneTypingKeepsTheirDraft(t *testing.T) {
	rig := newStashRig(t, time.Hour, "clean")
	closeTypingHold = time.Minute
	rig.types("mid sentence")
	rig.drafted(true)
	if _, err := rig.ops.c.request(frame{Type: "draft_stash", ID: "now", Target: stashSeat}); err == nil || !strings.Contains(err.Error(), "typed in") {
		t.Fatalf("stash while typing = %v", err)
	}
	if len(rig.drafts()) != 0 {
		t.Fatal("a refused stash kept a copy")
	}
}

func TestAFoldedPasteAndAShellLineStashWholeAndRestore(t *testing.T) {
	long := "first\nsecond\nthird\nfourth"
	for name, draft := range map[string]struct{ keys, want string }{
		"folded paste":      {"\x1b[200~" + long + "\x1b[201~", long},
		"words and a paste": {"see \x1b[200~" + long + "\x1b[201~", "see " + long},
		"shell line":        {"!ls -la", "!ls -la"},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newStashRig(t, time.Hour, "clean")
			rig.types(draft.keys)
			rig.drafted(true)
			reply, err := rig.stash("")
			if err != nil || reply.DraftID == "" {
				t.Fatalf("stash = %+v %v", reply, err)
			}
			rig.drafted(false)
			if got := rig.drafts()[0].Text; got != draft.want {
				t.Fatalf("stashed %q, want %q", got, draft.want)
			}
			if _, err := rig.ask("draft_restore", reply.DraftID); err != nil {
				t.Fatalf("restore: %v", err)
			}
			rig.drafted(true)
			if left := rig.drafts(); len(left) != 0 {
				t.Fatalf("restored but still stashed: %+v", left)
			}
			// Restored text is a draft like any other, so it can go round again.
			again, err := rig.stash("")
			if err != nil || rig.drafts()[0].Text != draft.want {
				t.Fatalf("second stash = %+v %v, %+v", again, err, rig.drafts())
			}
		})
	}
}

func TestRestoreRefusesABoxInUseAndDiscardDeletes(t *testing.T) {
	rig := newStashRig(t, time.Hour, "clean")
	rig.types("one")
	rig.drafted(true)
	first, err := rig.stash("")
	if err != nil {
		t.Fatalf("stash: %v", err)
	}
	rig.drafted(false)
	rig.types("two")
	rig.drafted(true)
	if _, err := rig.ask("draft_restore", first.DraftID); err == nil || !strings.Contains(err.Error(), "already holds a draft") {
		t.Fatalf("restore over a draft = %v", err)
	}
	if len(rig.drafts()) != 1 {
		t.Fatal("a refused restore lost the stash")
	}
	if _, err := rig.ask("draft_discard", first.DraftID); err != nil || len(rig.drafts()) != 0 {
		t.Fatalf("discard: %v", err)
	}
}

func TestLeftoverScreenTextIsRedrawnAndReleasedNotStashed(t *testing.T) {
	rig := newStashRig(t, time.Hour, "phantom")
	rig.drafted(true)
	reply, err := rig.stash(rig.director)
	if err != nil || reply.DraftID != "" || !strings.Contains(reply.Text, "nothing was stashed") {
		t.Fatalf("stash = %+v %v", reply, err)
	}
	rig.drafted(false)
	if len(rig.drafts()) != 0 {
		t.Fatalf("screen text was stashed: %+v", rig.drafts())
	}
}

func TestASeatCannotReadTheStash(t *testing.T) {
	testDaemon(t)
	client := dialTest(t)
	out := filepath.Join(t.TempDir(), "out")
	// The seat's own process asks, which is what the typing guard judges.
	client.spawn("eng-platform-beetle", "eng-platform", "Beetle",
		fmt.Sprintf(`%s %s > %s 2>&1; echo ASKED; exec cat`, os.Args[0], fakeDraftsAskCommand, out))
	client.until("ASKED")
	raw, err := os.ReadFile(out)
	if err != nil || !regexp.MustCompile(`cannot read or move`).Match(raw) {
		t.Fatalf("a seat's read = %q %v, want refused", raw, err)
	}
}

func TestClaudeDraftPrefersTheKeysOnlyWhenTheyMatchTheBox(t *testing.T) {
	for name, one := range map[string]struct {
		rows        []string
		typed       string
		want, spare string
	}{
		"keys keep the real line breaks": {[]string{"a long line that", "wrapped"}, "a long line that wrapped", "a long line that wrapped", ""},
		"a word delete the keys missed":  {[]string{"hello world"}, "hello wroldworld", "hello world", "hello wroldworld"},
		"no keys, as after an upgrade":   {[]string{"one", "two"}, "", "one\ntwo", ""},
	} {
		text, spare, err := claudeDraft(one.rows, false, one.typed, nil, 24)
		if err != nil || text != one.want || spare != one.spare {
			t.Errorf("%s: %q %q %v, want %q %q", name, text, spare, err, one.want, one.spare)
		}
	}
	if _, _, err := claudeDraft([]string{"[Pasted text #1 +9 lines]"}, false, "", nil, 24); err == nil {
		t.Error("a paste nobody saw typed was stashed as its placeholder")
	}
	got, err := unfold("a [Pasted text #1 +1 lines] b [Pasted text #2 +2 lines]", []string{"x\ny", "1\n2\n3"})
	if err != nil || got != "a x\ny b 1\n2\n3" {
		t.Errorf("unfold = %q %v", got, err)
	}
}

func TestADraftStoreKeepsAFileItCannotReadAndBoundsTheSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), draftsFile)
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var store draftStore
	if err := store.load(path); err == nil {
		t.Fatal("a damaged stash loaded")
	}
	for index := range maxStashedDrafts + 2 {
		if err := store.add(stashedDraft{ID: fmt.Sprint(index)}); err != nil {
			t.Fatal(err)
		}
	}
	if raw, err := os.ReadFile(path + ".unread"); err != nil || string(raw) != "not json" {
		t.Fatalf("the unreadable stash was lost: %q %v", raw, err)
	}
	ids := store.newestFirst()
	if len(ids) != maxStashedDrafts || ids[len(ids)-1].ID != "2" {
		t.Fatalf("kept %d, oldest %q", len(ids), ids[len(ids)-1].ID)
	}
}

func TestADraftsAgeAndPastesOutliveARestart(t *testing.T) {
	since := time.Now().Add(-23 * time.Hour).UTC().Round(time.Second)
	old := &ptySession{life: draftLife{since: since, touched: since, pastes: []string{"x\ny"}}}
	old.keys.tail = []rune("typed words")
	path := filepath.Join(t.TempDir(), "s.mail")
	if err := writeMail(path, savedMail{Draft: old.savedDraftLocked()}); err != nil {
		t.Fatal(err)
	}
	mail, err := readMail(path)
	if err != nil {
		t.Fatal(err)
	}
	next := &ptySession{}
	next.restoreDraftLocked(mail.Draft)
	if !next.life.touched.Equal(since) || string(next.keys.tail) != "typed words" || !slices.Equal(next.life.pastes, []string{"x\ny"}) {
		t.Fatalf("restored %+v", next.life)
	}
}

// The harnesses whose boxes are not read stash from the keys, so a record that may
// be short of the box must refuse rather than clear what it does not hold.
func TestAKeyRecordShortOfItsBoxIsNotStashed(t *testing.T) {
	codex := func() *ptySession { return &ptySession{seat: "codex", scr: newScreen(24, 80)} }
	seat := codex()
	for _, r := range "typed before the restart" {
		seat.typed(r)
	}
	seat.life.since = time.Now()
	saved := seat.savedDraftLocked()

	next := codex()
	next.life.blind = true
	next.restoreDraftLocked(saved)
	next.typed('!')
	if text, _, err := next.captureDraft(); err != nil || text != "typed before the restart!" || next.draft != len([]rune(text)) {
		t.Fatalf("after a restart = %q %d %v, want the whole record", text, next.draft, err)
	}

	for name, spoil := range map[string]func(*ptySession){
		"taken over with no record": func(s *ptySession) { s.life.blind = true },
		"a completion":              func(s *ptySession) { s.typed('@'); s.keys.lost = true },
		"a recalled line":           func(s *ptySession) { s.keys.recalled = true },
	} {
		s := codex()
		s.typed('x')
		spoil(s)
		if text, _, err := s.captureDraft(); err == nil {
			t.Errorf("%s: stashed %q", name, text)
		}
	}

	shell := &ptySession{kind: kindTerminal}
	for _, r := range "export KEY=value" {
		shell.typed(r)
	}
	shell.noteDraftLocked(time.Now())
	if shell.savedDraftLocked() != nil {
		t.Error("a shell's line would be written to disk")
	}
}

func TestTheDirectorStashesADraftOnAnotherHost(t *testing.T) {
	shortStash(t)
	mac, pod := linkedPair(t)
	director, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	worker, _ := mac.seatOn(t, "scientist-evie", "scientist", "Evie")
	seat := pod.client(t)
	seat.spawn("sysadmin-senior-stuck", "sysadmin-senior", "Stuck",
		fmt.Sprintf("stty raw -echo; exec %s %s clean", os.Args[0], fakeStashBoxCommand))
	seat.until("auto mode on")
	if err := seat.c.write(frame{Type: "input", Session: "sysadmin-senior-stuck", Data: []byte("over there")}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the pod reads the draft", func() bool { return pod.d.session("sysadmin-senior-stuck").view().Drafted })
	time.Sleep(closeTypingHold)
	ask := frame{Type: "draft_stash", Token: worker, Target: "sysadmin-senior-stuck@pod"}
	if _, err := mac.ask(t, ask); err == nil || !strings.Contains(err.Error(), "only the operator and the director") {
		t.Fatalf("a scientist's stash across hosts = %v", err)
	}
	mac.listed(t, director)
	ask.Token = director
	reply, err := mac.ask(t, ask)
	if err != nil || reply.Type != "draft_stashed" || reply.Session != "sysadmin-senior-stuck@pod" || strings.Contains(reply.Text, "over there") {
		t.Fatalf("the director's stash = %+v %v", reply, err)
	}
	if drafts := pod.d.drafts.newestFirst(); len(drafts) != 1 || drafts[0].Text != "over there" {
		t.Fatalf("the pod keeps %+v", drafts)
	}
	if len(mac.d.drafts.newestFirst()) != 0 {
		t.Fatal("the draft left its host")
	}
}

// The daemon's own 24h default, on a draft the record dates 25h back.
func TestADayOldDraftIsStashedByTheNextDaemonAndItsMessageDelivers(t *testing.T) {
	t.Setenv(testCloseHoldEnv, "200ms")
	rig := newHoldRig(t)
	rig.startDaemon()
	_, sender := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	seat := dialTest(t)
	seat.spawn(stashSeat, "eng-junior", "Beetle-Ox",
		fmt.Sprintf("stty raw -echo; exec %s %s clean", os.Args[0], fakeStashBoxCommand))
	seat.until("auto mode on")
	if err := seat.c.write(frame{Type: "input", Session: stashSeat, Data: []byte("yesterday's thought")}); err != nil {
		t.Fatal(err)
	}
	seat.until("yesterday's thought")
	if state := sendAs(t, sender, stashSeat, "ping"); state.State != "held" {
		t.Fatalf("state = %+v, want held", state)
	}
	rig.killDaemon(syscall.SIGTERM)
	path := mailFileOf(t, rig, stashSeat)
	mail, err := readMail(path)
	if err != nil || mail.Draft == nil || mail.Draft.Typed != "yesterday's thought" {
		t.Fatalf("the draft was not kept for the next daemon: %+v %v", mail.Draft, err)
	}
	then := time.Now().Add(-25 * time.Hour).UTC()
	mail.Draft.Since, mail.Draft.Touched = then, then
	if err := writeMail(path, mail); err != nil {
		t.Fatal(err)
	}

	rig.startDaemon()
	seen := dialTest(t)
	if _, err := seen.c.request(frame{Type: "attach", Session: stashSeat, Replay: true, Rows: 24, Cols: 100}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	seen.until("ping\r\n")
	var drafts []stashedDraft
	waitFor(t, "the stash listed", 5*time.Second, func() bool {
		c, err := dialDaemon(false)
		if err != nil {
			return false
		}
		defer c.Close()
		reply, err := c.request(frame{Type: "drafts"})
		if err == nil && reply.Drafts != nil {
			drafts = *reply.Drafts
		}
		return len(drafts) == 1
	})
	if drafts[0].By != draftByAuto || drafts[0].Text != "yesterday's thought" || !drafts[0].TypedAt.Equal(then) {
		t.Fatalf("drafts = %+v", drafts)
	}
}
