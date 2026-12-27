package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

// COI-4105: a new seat drew a dead seat's name and overwrote the dead seat's record.

func TestADrawPassesByADeadSeatsNameThatCanStillBeResumed(t *testing.T) {
	inOrder(t)
	ended := time.Now().UTC()
	ledger := []ledgerEntry{
		{Name: "eng-platform-fast-angie", Role: "eng-platform", Identity: "Fast Angie", Seat: "claude", Conversation: newConversationID(), Started: ended, Ended: &ended, Lost: true},
		// A claude record with no conversation cannot be resumed, so it holds nothing.
		{Name: "eng-platform-calm-angie", Role: "eng-platform", Identity: "Calm Angie", Seat: "claude", Started: ended, Ended: &ended},
	}
	if plan := dryRunPlanWithLedger(t, nil, ledger, "eng-platform", "claude"); plan.Identity.Name != "Calm Angie" {
		t.Errorf("a new seat drew %q, want Calm Angie past the resumable Fast Angie", plan.Identity.Name)
	}
	if plan := dryRunPlanWithLedger(t, nil, ledger, "--prefer-identity", "Fast Angie", "eng-platform", "claude"); plan.Identity.Name != "Fast Angie" {
		t.Errorf("resuming Fast Angie itself came back as %q", plan.Identity.Name)
	}
}

func TestANewSeatUnderADeadSeatsNameKeepsBothResumable(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv(stateDirEnv, state)
	const name = "eng-platform-quiet-angie"
	dead, died := newConversationID(), time.Now().Add(-time.Hour).UTC()
	started := died.Add(-time.Hour)
	if err := writeLedger(state, ledgerEntry{Name: name, Role: "eng-platform", Identity: "Quiet Angie", Seat: "claude", Cwd: "/",
		Conversation: dead, Started: started, Ended: &died, Lost: true}); err != nil {
		t.Fatal(err)
	}
	deadFile := readLedger(state)[0].path

	// A launch naming the seat itself, as --identity does, collides anyway.
	testDaemon(t)
	fresh := newConversationID()
	tc := dialTest(t)
	if _, err := tc.c.request(frame{
		Type: "spawn", Session: name, Role: "eng-platform", Identity: "Quiet Angie", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", "exit 0", "x", "--session-id", fresh}, Env: os.Environ(), Cwd: "/", Rows: 24, Cols: 80,
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "both records, the new one ended", 10*time.Second, func() bool {
		entries := readLedger(state)
		return len(entries) == 2 && entries[1].Ended != nil
	})
	if kept, ok := readLedgerFile(deadFile); !ok || kept.Conversation != dead || !kept.Lost {
		t.Fatalf("the dead seat's record was overwritten: %+v", kept)
	}

	out := &bytes.Buffer{}
	command := &cli.Command{Name: "aterm", Writer: out, Commands: []*cli.Command{newResumeCommand()}}
	if err := command.Run(context.Background(), []string{"aterm", "resume", "--list"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out.String(), name+"  "); got != 2 || strings.Contains(out.String(), "not resumable") {
		t.Fatalf("resume --list shows %d resumable %s records, want both:\n%s", got, name, out)
	}

	// While the new seat is live, its record is hidden and the dead one is still offered.
	entries, live := readLedger(state), map[string]bool{name: true}
	listed := &bytes.Buffer{}
	if err := listResumable(listed, entries, live); err != nil || strings.Count(listed.String(), name) != 1 || !strings.Contains(listed.String(), "dead, holder gone") {
		t.Fatalf("with the new seat live the list is:\n%s", listed)
	}
	if got, err := findResumable(entries, live, name); err != nil || got.Conversation != dead {
		t.Fatalf("resume %s picked %+v, %v, want the dead seat", name, got, err)
	}
}
