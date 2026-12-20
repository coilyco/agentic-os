package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const restartConversation = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"

func TestLostPredecessorIsTheLastRunThatEndedUnasked(t *testing.T) {
	boot := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	before := boot.Add(-time.Hour)
	at := func(when time.Time) *time.Time { return &when }
	entry := func(started time.Time, ended *time.Time, lost bool) ledgerEntry {
		return ledgerEntry{Name: "seat", Conversation: restartConversation, Started: started, Ended: ended, Lost: lost}
	}
	for _, testCase := range []struct {
		name    string
		entries []ledgerEntry
		live    map[string]time.Time
		want    bool
	}{
		{"a holder that went without an exit", []ledgerEntry{entry(before, at(boot.Add(time.Hour)), true)}, nil, true},
		{"a record never closed", []ledgerEntry{entry(before, nil, false)}, nil, true},
		{"still running", []ledgerEntry{entry(before, nil, false)}, map[string]time.Time{"seat": before}, false},
		{"ended as the host went down", []ledgerEntry{entry(before, at(boot.Add(-time.Minute)), false)}, nil, true},
		{"ended long before the boot", []ledgerEntry{entry(before, at(boot.Add(-30*time.Minute)), false)}, nil, false},
		{"started and ended since the boot", []ledgerEntry{entry(boot.Add(time.Minute), at(boot.Add(2*time.Minute)), false)}, nil, false},
		{"only the newest run counts", []ledgerEntry{entry(before, nil, true), entry(boot.Add(time.Minute), at(boot.Add(time.Hour)), false)}, nil, false},
		{"no record", nil, nil, false},
	} {
		if _, got := lostPredecessor(testCase.entries, restartConversation, testCase.live, boot); got != testCase.want {
			t.Errorf("%s: lost = %v, want %v", testCase.name, got, testCase.want)
		}
	}
	if _, lost := lostPredecessor([]ledgerEntry{{Name: "seat"}}, "", nil, boot); lost {
		t.Error("a launch that resumes nothing has no predecessor")
	}
}

func TestLaunchShadowIsTheCodeAosWasGiven(t *testing.T) {
	for _, testCase := range []struct {
		name string
		argv []string
		want string
	}{
		{"the launch", []string{"aos", "_native-shadow", "--harness", "claude", "--session-id", "zx44", "--", "claude"}, "zx44"},
		{"a harness id is not a shadow", []string{"aos", "_native-shadow", "--", "claude", "--session-id", restartConversation}, ""},
		{"no shadow", []string{"claude", "--session-id", restartConversation}, ""},
	} {
		if got := launchShadow(testCase.argv); got != testCase.want {
			t.Errorf("%s: launchShadow = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

// restartTranscript writes a claude transcript, each line a minute after the last.
func restartTranscript(t *testing.T, home string, start time.Time, lines ...string) string {
	t.Helper()
	dir := filepath.Join(home, ".claude", "projects", "toy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for index, line := range lines {
		stamp := start.Add(time.Duration(index) * time.Minute).Format(time.RFC3339)
		fmt.Fprintf(&out, `{"timestamp":%q,%s}`+"\n", stamp, line)
	}
	path := filepath.Join(dir, restartConversation+".jsonl")
	if err := os.WriteFile(path, []byte(out.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func toolCall(id, tool, input string) string {
	return fmt.Sprintf(`"type":"assistant","message":{"content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}]}`, id, tool, input)
}

func toolAnswer(id, result string) string {
	return fmt.Sprintf(`"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":%q}]},"toolUseResult":%s`, id, result)
}

func TestClaudeOpenJobsListsOnlyWhatNothingEnded(t *testing.T) {
	start := time.Date(2026, 5, 2, 9, 0, 0, 0, time.UTC)
	path := restartTranscript(t, t.TempDir(), start,
		toolCall("c0", "Bash", `{"description":"from an earlier run"}`),
		toolAnswer("c0", `{"backgroundTaskId":"old"}`),
		toolCall("c1", "Bash", `{"description":"serve the site","command":"TOKEN=hunter2 serve"}`),
		toolAnswer("c1", `{"backgroundTaskId":"serving"}`),
		toolCall("c2", "Bash", `{"description":"run the suite"}`),
		toolAnswer("c2", `{"backgroundTaskId":"finished"}`),
		`"type":"queue-operation","content":"<task-notification>\n<task-id>finished</task-id>\n<status>completed</status>\n</task-notification>"`,
		toolCall("c3", "Monitor", `{"description":"watch the log"}`),
		toolAnswer("c3", `{"taskId":"watching","persistent":true,"timeoutMs":1000}`),
		`"type":"user","message":{"content":"<task-notification>\n<task-id>watching</task-id>\n<event>a line</event>\n</task-notification>"}`,
		toolCall("c4", "Monitor", `{"description":"timed watch"}`),
		toolAnswer("c4", `{"taskId":"expired","persistent":false,"timeoutMs":60000}`),
		toolCall("c5", "Agent", `{"description":"review the diff"}`),
		toolAnswer("c5", `{"agentId":"reviewing","status":"async_launched"}`),
		toolCall("c6", "Agent", `{"description":"stopped on purpose"}`),
		toolAnswer("c6", `{"agentId":"stopped","status":"async_launched"}`),
		toolCall("c7", "TaskStop", `{"task_id":"stopped"}`),
		toolCall("c8", "Bash", `{"description":"foreground"}`),
		toolAnswer("c8", `{"stdout":"done"}`),
	)

	jobs, err := claudeOpenJobs(path, start.Add(2*time.Minute), start.Add(time.Hour), time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, job := range jobs {
		got = append(got, job.ID+" "+job.Tool+" "+job.Description)
	}
	want := []string{"serving Bash serve the site", "watching Monitor watch the log", "reviewing Agent review the diff"}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Fatalf("open jobs = %q, want %q", got, want)
	}
}

// The whole point: a resumed seat reads about the loss before anything else is typed.
func TestAResumedSeatsFirstInputNamesTheLoss(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.holdDir = testHoldDir(t)
	// A closing seat still writes its record, so cleanup must not insist on an empty dir.
	d.ledgerDir = testHoldDir(t)
	home := t.TempDir()
	started := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	restartTranscript(t, home, started,
		toolCall("c1", "Bash", `{"description":"serve the site"}`),
		toolAnswer("c1", `{"backgroundTaskId":"serving"}`),
	)
	if err := writeLedger(d.ledgerDir, ledgerEntry{
		Format: ledgerFormat, Name: "frontend-eng-sprite", Role: "frontend-eng", Identity: "Sprite", Seat: "claude",
		Conversation: restartConversation, Home: home, Started: started, Lost: true,
		Argv: []string{"aos", "_native-shadow", "--session-id", "ab12", "--", "claude"},
	}); err != nil {
		t.Fatal(err)
	}
	var asked []string
	d.recoverShadow = func(old, successor, harness string) (string, error) {
		asked = []string{old, successor, harness}
		return "Old shadow /tmp/gone: gone.", nil
	}
	// No terminal echo, which cat's copy would otherwise land in the middle of.
	script := `stty -echo; printf 'Try "\r\033[2K'; printf 'UP\033[?2004h\n'; cat`
	s, err := d.spawn(frame{
		Session: "frontend-eng-sprite", Role: "frontend-eng", Identity: "Sprite", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", script, "_native-shadow", "--session-id", "cd34", "--", "--resume", restartConversation},
		Env:  append(os.Environ(), "HOME="+home, "AOS_NATIVE_SESSION=caller", "CLAUDE_CONFIG_DIR="+filepath.Join(home, ".claude")),
		Cwd:  "/", Rows: 40, Cols: 200,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	endOnCleanup(t, s)
	watcher := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, watcher, "welcome")
	if _, err := watcher.request(frame{Type: "attach", Session: s.name, Rows: 40, Cols: 200, Replay: true}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	var seen bytes.Buffer
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(seen.String(), "before relying on anything from before.") {
		if time.Now().After(deadline) {
			t.Fatalf("the seat never received the brief:\n%q", seen.String())
		}
		seen.Write(nextFrame(t, watcher, "output").Data)
	}

	for _, want := range []string{"Restart brief.", "is dead", "Old shadow /tmp/gone: gone.", "serving (Bash): serve the site"} {
		if !strings.Contains(seen.String(), want) {
			t.Errorf("brief lacks %q:\n%q", want, seen.String())
		}
	}
	if strings.Join(asked, " ") != "ab12 cd34 claude" {
		t.Errorf("recovery asked with %q, want the old shadow, the new one and the harness", asked)
	}
}

func TestAFreshLaunchGetsNoBrief(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.ledgerDir = t.TempDir()
	if brief := d.restartBrief(frame{Seat: "claude", Argv: []string{"claude", "--session-id", restartConversation}}, time.Now()); brief != "" {
		t.Fatalf("brief = %q, want none", brief)
	}
}

func TestJobsAreReadFromTheOldRecordWhenTheResumeCannotSeeThem(t *testing.T) {
	home := t.TempDir()
	started := time.Date(2026, 5, 2, 9, 0, 0, 0, time.UTC)
	restartTranscript(t, home, started,
		toolCall("c1", "Bash", `{"description":"serve the site"}`),
		toolAnswer("c1", `{"backgroundTaskId":"serving"}`),
	)
	prior := ledgerEntry{Name: "seat", Seat: "claude", Conversation: restartConversation, Home: home, Started: started}
	successor := prior
	successor.Home = t.TempDir()

	lines := jobsBrief(successor, prior, started.Add(time.Hour), time.Time{})

	if text := strings.Join(lines, "\n"); !strings.Contains(text, "serving (Bash): serve the site") {
		t.Fatalf("jobs = %q", text)
	}
}

// A real shutdown wrote killed for jobs that were running seconds before the boot.
func TestAJobKilledByTheShutdownStillReadsAsDied(t *testing.T) {
	start := time.Date(2026, 5, 2, 9, 0, 0, 0, time.UTC)
	ending := func(id, status string) string {
		return fmt.Sprintf(`"type":"queue-operation","content":"<task-notification>\\n<task-id>%s</task-id>\\n<status>%s</status>\\n</task-notification>"`, id, status)
	}
	path := restartTranscript(t, t.TempDir(), start,
		toolCall("c1", "Bash", `{"description":"killed early"}`),
		toolAnswer("c1", `{"backgroundTaskId":"early"}`),
		ending("early", "killed"),
		toolCall("c2", "Bash", `{"description":"serve the site"}`),
		toolAnswer("c2", `{"backgroundTaskId":"serving"}`),
		toolCall("c3", "Bash", `{"description":"build"}`),
		toolAnswer("c3", `{"backgroundTaskId":"built"}`),
		ending("serving", "killed"),
		ending("built", "completed"),
	)

	jobs, err := claudeOpenJobs(path, start, start.Add(time.Hour), start.Add(7*time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	if len(jobs) != 1 || jobs[0].ID != "serving" {
		t.Fatalf("open jobs = %+v, want only the one the shutdown killed", jobs)
	}
}
