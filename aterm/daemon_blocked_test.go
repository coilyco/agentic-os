package main

import (
	"strings"
	"testing"
	"time"
)

// COI-4764: a director hears about a seat waiting on a person.

func shortBlockedGrace(t *testing.T) {
	t.Helper()
	held, start, every := heldGrace, startGrace, blockedEvery
	t.Cleanup(func() { heldGrace, startGrace, blockedEvery = held, start, every })
	heldGrace, startGrace, blockedEvery = 200*time.Millisecond, time.Hour, 50*time.Millisecond
}

const permissionCard = `printf 'Bash(rm -rf build)\nDo you want to proceed?\n'; sleep 30`

func TestTheDirectorHearsOfASeatHeldAtAPrompt(t *testing.T) {
	shortBlockedGrace(t)
	testDaemon(t)
	director := spawnDirector(t, pasteCat)
	dialTest(t).spawn("eng-platform-stuck", "eng-platform", "Stuck", permissionCard)
	director.until("eng-platform-stuck (eng-platform claude) has waited at a permission prompt")
	director.until("Do you want to proceed?")
}

func TestAPeersDirectorHearsOfASeatWithNoDirectorOfItsOwn(t *testing.T) {
	shortBlockedGrace(t)
	mac, pod := linkedPair(t)
	// A mesh test's daemons skip runDaemon, which starts the watcher.
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go pod.d.watchBlocked(done, blockedEvery)
	// Not claude: a fake claude draws no input box, so a card the notice quotes can read
	// as one on its own screen, depending on where the line wraps.
	director := mac.client(t)
	director.spawnSeat("prod-director-griffin", "prod-director", "Griffin", "goose", `printf 'READY\033[?2004h\n'; cat`)
	director.until("READY")
	pod.client(t).spawn("eng-platform-stuck", "eng-platform", "Stuck", permissionCard)
	director.until("[from aterm daemon] on pod: eng-platform-stuck")
	// The delivery logs after the director shows it, and must finish inside the test.
	eventually(t, "the notice is delivered", func() bool {
		s := mac.d.session("prod-director-griffin")
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.sending == nil && len(s.pending) == 0
	})
}

func TestScreenExcerptKeepsThePromptAndItsBound(t *testing.T) {
	excerpt := screenExcerpt("claude", []string{"╭──────╮", "│ Bash(ls) │", "Do you want to proceed?", "\x1b]0;x"})
	if !strings.HasPrefix(excerpt, "Bash(ls) / Do you want to proceed?") || strings.ContainsRune(excerpt, '\x1b') {
		t.Fatalf("excerpt = %q", excerpt)
	}
	long := screenExcerpt("claude", []string{strings.Repeat("word ", 500)})
	if len([]rune(long)) > maxBlockedScreen {
		t.Fatalf("an excerpt of %d runes passed the bound", len([]rune(long)))
	}
}

func TestOnlyALiveGoosePromptHoldsTheSeat(t *testing.T) {
	const asks = "  Goose would like to call the above tool, do you allow?"
	if got := heldScreen("goose", "◆"+asks+"\n│  ● Allow"); got != screenPermission {
		t.Fatalf("a waiting approval read %q", got)
	}
	if got := heldScreen("goose", "◇"+asks+"\n│  Allow\n( O)> "); got != "" {
		t.Fatalf("an answered approval still read %q", got)
	}
}
