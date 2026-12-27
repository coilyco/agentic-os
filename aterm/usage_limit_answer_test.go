package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// COI-5364: a claude seat left on the usage-limit menu past its reset is answered.

func TestTheUsageLimitMenuIsAnsweredOnlyPastItsReset(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { u := now.Add(d); return &u }
	since, typed := now.Add(-5*time.Hour), time.Time{}
	for name, tc := range map[string]struct {
		view  *limitView
		done  limitAnswered
		typed time.Time
		want  limitStep
	}{
		"no menu":             {nil, limitAnswered{}, typed, limitWait},
		"reset still ahead":   {&limitView{Card: true, Until: at(time.Hour)}, limitAnswered{}, typed, limitWait},
		"just over":           {&limitView{Card: true, Until: at(-10 * time.Second), Over: true}, limitAnswered{}, typed, limitWait},
		"over past the grace": {&limitView{Card: true, Until: at(-2 * time.Minute), Over: true}, limitAnswered{}, typed, limitEscape},
		"a person just typed": {&limitView{Card: true, Until: at(-2 * time.Minute), Over: true}, limitAnswered{}, now.Add(-time.Second), limitWait},
		"first try settling":  {&limitView{Card: true, Until: at(-2 * time.Minute), Over: true}, limitAnswered{tries: 1, last: now.Add(-5 * time.Second)}, typed, limitWait},
		"second try":          {&limitView{Card: true, Until: at(-2 * time.Minute), Over: true}, limitAnswered{tries: 1, last: now.Add(-time.Minute)}, typed, limitEscape},
		"tries settling":      {&limitView{Card: true, Until: at(-2 * time.Minute), Over: true}, limitAnswered{tries: 2, last: now.Add(-5 * time.Second)}, typed, limitWait},
		"tries spent":         {&limitView{Card: true, Until: at(-2 * time.Minute), Over: true}, limitAnswered{tries: 2, last: now.Add(-time.Minute)}, typed, limitTell},
		"already told":        {&limitView{Card: true, Until: at(-2 * time.Minute), Over: true}, limitAnswered{tries: 2, last: now.Add(-time.Minute), told: true}, typed, limitWait},
	} {
		if got := nextLimitStep(tc.view, since, tc.typed, tc.done, now); got != tc.want {
			t.Errorf("%s: step %d, want %d", name, got, tc.want)
		}
	}
	unreadable := &limitView{Card: true}
	if got := nextLimitStep(unreadable, now.Add(-10*time.Minute), typed, limitAnswered{}, now); got != limitWait {
		t.Errorf("an unreadable reset, early: step %d, want a wait", got)
	}
	if got := nextLimitStep(unreadable, since, typed, limitAnswered{}, now); got != limitTell {
		t.Errorf("an unreadable reset past the wait: step %d, want a director told", got)
	}
}

// limitMenuScript prints the captured menu with its reset moved to resets, then reports
// what key reached it.
func limitMenuScript(t *testing.T, resets time.Time) string {
	t.Helper()
	fixture, err := os.ReadFile(filepath.Join(claudeScreens, "usage-limit.txt"))
	if err != nil {
		t.Fatal(err)
	}
	stamp := resets.UTC().Format("Jan 2, 3:04pm")
	menu := filepath.Join(t.TempDir(), "menu.txt")
	if err := os.WriteFile(menu, []byte(strings.Replace(string(fixture), "Dec 18, 10pm", stamp, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	return `printf 'READY\033[?2004h\n'; cat ` + menu + `; bash -c 'IFS= read -rsn1 k; [ "$k" = "$(printf "\033")" ] && echo DISMISSED-BY-ESCAPE || echo OTHER-KEY'; exec cat`
}

func shortLimitGraces(t *testing.T) {
	t.Helper()
	shortBlockedGrace(t)
	grace, settle, unknown := limitAnswerGrace, limitAnswerSettle, limitUnknownWait
	t.Cleanup(func() { limitAnswerGrace, limitAnswerSettle, limitUnknownWait = grace, settle, unknown })
	limitAnswerGrace, limitAnswerSettle, limitUnknownWait = time.Minute, 300*time.Millisecond, 400*time.Millisecond
}

func TestASeatLeftOnTheMenuPastItsResetGetsEscape(t *testing.T) {
	shortLimitGraces(t)
	testDaemon(t)
	seat := dialTest(t)
	seat.spawnSeat("stuck-claude", "frontend-eng", "Imp", "claude", limitMenuScript(t, time.Now().Add(-3*time.Minute)))
	seat.until("DISMISSED-BY-ESCAPE")
}

func TestASeatOnTheMenuBeforeItsResetIsLeftAlone(t *testing.T) {
	shortLimitGraces(t)
	testDaemon(t)
	seat := dialTest(t)
	seat.spawnSeat("waiting-claude", "frontend-eng", "Imp", "claude", limitMenuScript(t, time.Now().Add(2*time.Hour)))
	seat.until("Switch to usage credits")
	time.Sleep(time.Second)
	if out := seat.output.String(); strings.Contains(out, "DISMISSED") || strings.Contains(out, "OTHER-KEY") {
		t.Fatalf("a key reached a menu whose limit has not reset:\n%q", out)
	}
}

func TestADirectorHearsOfAMenuWhoseResetCannotBeRead(t *testing.T) {
	shortLimitGraces(t)
	testDaemon(t)
	director := spawnDirector(t, pasteCat)
	menu := filepath.Join(t.TempDir(), "menu.txt")
	if err := os.WriteFile(menu, []byte("  What do you want to do?\n\n  ❯ 1. "+claudeLimitMenu+"\n    2. Switch to usage credits\n\n  enter to confirm · esc to cancel\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dialTest(t).spawnSeat("blind-claude", "frontend-eng", "Imp", "claude", `printf 'READY\033[?2004h\n'; cat `+menu+`; exec cat`)
	director.until("has sat at the usage-limit menu")
	director.until("its reset time is unreadable")
}
