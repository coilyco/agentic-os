package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func statusB64(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

func osc7501(body string) []byte { return []byte("\x1b]7501;" + body + "\x1b\\") }

func report(t *testing.T, p *programStatus, body string) {
	t.Helper()
	p.scan(osc7501(body), time.Now())
}

func TestAProbeIsRecognisedWholeAndSplitAtEveryByte(t *testing.T) {
	whole := osc7501("?")
	var p programStatus
	if !p.scan(whole, time.Now()) {
		t.Fatal("a whole probe was not seen")
	}
	for cut := 1; cut < len(whole); cut++ {
		var q programStatus
		first := q.scan(whole[:cut], time.Now())
		second := q.scan(whole[cut:], time.Now())
		if first == second {
			t.Fatalf("split at %d: seen %v then %v, want exactly one", cut, first, second)
		}
	}
}

func TestAReportSplitAtEveryByteIsReadOnce(t *testing.T) {
	whole := osc7501("state=blocked:kind=permission:app=claude-code:msg=" + statusB64("Allow Bash?"))
	for cut := 1; cut < len(whole); cut++ {
		var p programStatus
		p.scan(whole[:cut], time.Now())
		p.scan(whole[cut:], time.Now())
		rec, ok := p.reading()
		if !ok || rec.state != reportBlocked || rec.kind != "permission" || rec.msg != "Allow Bash?" {
			t.Fatalf("split at %d: read %+v ok=%v", cut, rec, ok)
		}
	}
}

func TestEachStateMapsToTheSeatsStateAndAScreenCardOutranksIt(t *testing.T) {
	cases := []struct {
		body, inferred, want string
	}{
		{"state=blocked:kind=permission", stateIdle, statePrompt},
		{"state=working", stateIdle, stateBusy},
		{"state=idle", stateBusy, stateIdle},
		{"state=done", stateBusy, stateIdle},
		{"state=error", stateBusy, stateIdle},
		{"state=idle", statePrompt, statePrompt},
		{"state=working", statePrompt, statePrompt},
	}
	for _, test := range cases {
		var p programStatus
		report(t, &p, test.body)
		if got := p.over(test.inferred, time.Second); got != test.want {
			t.Errorf("%s over %s = %s, want %s", test.body, test.inferred, got, test.want)
		}
	}
	var none programStatus
	if got := none.over(stateBusy, time.Second); got != stateBusy {
		t.Errorf("no report changed the inferred state to %s", got)
	}
}

func TestAWorkingRecordGivesWayToTheScreenOnceOutputStops(t *testing.T) {
	var p programStatus
	report(t, &p, "state=working")
	if got := p.over(stateIdle, reportedStale-time.Second); got != stateBusy {
		t.Fatalf("a recent working record = %s, want busy", got)
	}
	if got := p.over(stateIdle, reportedStale); got != stateIdle {
		t.Fatalf("a working record a minute quiet = %s, want the screen's idle", got)
	}
	report(t, &p, "state=blocked:kind=question")
	if got := p.over(stateIdle, time.Hour); got != statePrompt {
		t.Fatalf("a blocked record an hour quiet = %s, want prompt, since waiting is quiet", got)
	}
}

func TestADoneRecordSurvivesAndAReportReplacesItsRecordWhole(t *testing.T) {
	var p programStatus
	report(t, &p, "state=working:app=brew:msg="+statusB64("Installing"))
	report(t, &p, "state=done")
	rec, _ := p.reading()
	if rec.state != reportDone || rec.app != "" || rec.msg != "" {
		t.Fatalf("the second report kept keys it did not send: %+v", rec)
	}
}

func TestAChildThatIsBlockedHoldsTheSeatAndClearRemovesItsBranch(t *testing.T) {
	var p programStatus
	report(t, &p, "state=idle")
	report(t, &p, "state=blocked:kind=auth:id=agent/2/tool")
	if got := p.over(stateIdle, time.Second); got != statePrompt {
		t.Fatalf("a blocked child over an idle root = %s, want prompt", got)
	}
	report(t, &p, "state=clear:id=agent/2")
	if got := p.over(stateIdle, time.Second); got != stateIdle || len(p.records) != 1 {
		t.Fatalf("after clearing the branch = %s with %d records, want idle with the root", got, len(p.records))
	}
	report(t, &p, "state=clear")
	if len(p.records) != 0 {
		t.Fatalf("clear with no id left %d records", len(p.records))
	}
}

func TestAReportThatBreaksARuleChangesNothing(t *testing.T) {
	long := strings.Repeat("a", maxStatusMsgDec+1)
	cases := map[string]string{
		"control character in msg": "state=working:msg=" + statusB64("a\nb"),
		"c1 control in title":      "state=working:title=" + statusB64("a\u0085b"),
		"msg decodes over 2048":    "state=working:msg=" + statusB64(long),
		"not base64":               "state=working:msg=abcde",
		"invalid utf8":             "state=working:msg=" + base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe}),
		"unknown state":            "state=sleeping",
		"no state":                 "app=brew",
		"empty id":                 "state=working:id=",
		"id with a bad segment":    "state=working:id=a//b",
		"id nine levels deep":      "state=working:id=a/b/c/d/e/f/g/h/i",
		"id over 128":              "state=working:id=" + strings.Repeat("a/", 63) + "abc",
		"segment over 32":          "state=working:id=" + strings.Repeat("a", 33),
	}
	for name, body := range cases {
		var p programStatus
		report(t, &p, "state=idle:app=keep")
		report(t, &p, body)
		rec, ok := p.reading()
		if !ok || rec.state != reportIdle || rec.app != "keep" || len(p.records) != 1 {
			t.Errorf("%s: the stored record changed to %+v (%d records)", name, rec, len(p.records))
		}
	}
}

func TestAReportOverFourKilobytesIsDiscardedAndTheStreamStillReads(t *testing.T) {
	var p programStatus
	big := "state=working:app=" + strings.Repeat("a", maxStatusSeq)
	p.scan(osc7501(big), time.Now())
	if len(p.records) != 0 {
		t.Fatal("an oversize report was stored")
	}
	if len(p.pending) != 0 {
		t.Fatalf("an oversize report left %d bytes pending", len(p.pending))
	}
	report(t, &p, "state=done")
	if rec, ok := p.reading(); !ok || rec.state != reportDone {
		t.Fatal("the report after an oversize one was not read")
	}
}

func TestAnUnterminatedReportNeverHoldsMoreThanTheCap(t *testing.T) {
	var p programStatus
	p.scan(statusOpen, time.Now())
	for range 40 {
		p.scan([]byte(strings.Repeat("a", 512)), time.Now())
	}
	if len(p.pending) > maxStatusSeq {
		t.Fatalf("pending grew to %d bytes", len(p.pending))
	}
}

func TestUnknownKeysAndMalformedPairsAreSkippedAndTheRestRead(t *testing.T) {
	var p programStatus
	report(t, &p, "state=working:future=1:novalue:=x:kind=permission:progress=40:app=cargo:state=idle")
	rec, ok := p.reading()
	if !ok || rec.state != reportIdle || rec.app != "cargo" || rec.kind != "" || rec.progress != -1 {
		t.Fatalf("read %+v ok=%v, want the last state, app kept, kind and progress dropped", rec, ok)
	}
	report(t, &p, "state=blocked:kind=nonsense:progress=101")
	if rec, _ := p.reading(); rec.kind != "" || rec.progress != -1 {
		t.Fatalf("an unrecognised kind or progress over 100 was kept: %+v", rec)
	}
	report(t, &p, "state=working:progress=+5")
	if rec, _ := p.reading(); rec.progress != -1 {
		t.Fatalf("progress with a sign was kept: %+v", rec)
	}
}

func TestInvisibleFormattingIsStrippedFromWhatAClientSees(t *testing.T) {
	var p programStatus
	report(t, &p, "state=done:msg="+statusB64("ok\u202egnp.exe"))
	if view := p.view(); view == nil || strings.ContainsRune(view.Msg, '\u202e') {
		t.Fatalf("a direction override reached the view: %+v", view)
	}
}

func TestTheStoreKeepsAtMost256RecordsAndDropsTheLeastRecentlyUpdated(t *testing.T) {
	var p programStatus
	start := time.Now()
	for i := range maxStatusRecs + 20 {
		p.scan(osc7501(fmt.Sprintf("state=working:id=job%d", i)), start.Add(time.Duration(i)*time.Second))
	}
	if len(p.records) != maxStatusRecs {
		t.Fatalf("holds %d records, want %d", len(p.records), maxStatusRecs)
	}
	if _, kept := p.records["job0"]; kept {
		t.Fatal("the least recently updated record was kept")
	}
	if _, kept := p.records[fmt.Sprintf("job%d", maxStatusRecs+19)]; !kept {
		t.Fatal("the newest record was dropped")
	}
}

// inputs is every input frame the holder has been sent.
func inputs(sink *frameSink) [][]byte {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	var out [][]byte
	for _, message := range sink.frames {
		if message.Type == "input" {
			out = append(out, message.Data)
		}
	}
	return out
}

func waitInputs(t *testing.T, sink *frameSink, want int) [][]byte {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := inputs(sink); len(got) >= want {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	return inputs(sink)
}

func reportingSeat(t *testing.T, kind string) (*ptySession, *frameSink, *[]string) {
	t.Helper()
	s, sink := sizedSession(t)
	var mu sync.Mutex
	var lines []string
	s.d = newDaemon(func(format string, args ...any) {
		mu.Lock()
		lines = append(lines, fmt.Sprintf(format, args...))
		mu.Unlock()
	})
	s.seat, s.kind, s.started, s.scr = "claude", kind, time.Now().Add(-time.Hour), newScreen(5, 40)
	s.promptSeen = s.started
	return s, sink, &lines
}

func TestTheDaemonAnswersAProbeWithTheSupportedStatesAndNothingElse(t *testing.T) {
	s, sink, _ := reportingSeat(t, "")
	s.output([]byte("plain text\r\n"))
	s.output(osc7501("?"))
	got := waitInputs(t, sink, 1)
	if len(got) != 1 || string(got[0]) != string(statusReply) {
		t.Fatalf("typed %q, want exactly the one reply %q", got, statusReply)
	}
	want := "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"
	if string(statusReply) != want {
		t.Fatalf("reply bytes = %q, want %q", statusReply, want)
	}
	s.output(osc7501("state=working"))
	time.Sleep(100 * time.Millisecond)
	if len(inputs(sink)) != 1 {
		t.Fatalf("a report was answered: %q", inputs(sink))
	}
}

func TestAProbeInAnAdoptedHoldersReplayIsNotAnswered(t *testing.T) {
	s, sink, _ := reportingSeat(t, "")
	probe := osc7501("?")
	s.replayEnd = int64(len(probe)) + 10
	s.output(probe)
	time.Sleep(100 * time.Millisecond)
	if len(inputs(sink)) != 0 {
		t.Fatalf("a replayed probe was answered: %q", inputs(sink))
	}
	s.outputOffset = s.replayEnd
	s.output(probe)
	if got := waitInputs(t, sink, 1); len(got) != 1 {
		t.Fatalf("a live probe after the replay was answered %d times, want once", len(got))
	}
}

func TestAReplayRebuildsTheRecordsWithoutAnsweringAnything(t *testing.T) {
	s, sink, _ := reportingSeat(t, "")
	s.replayEnd = 1 << 20
	s.output(osc7501("state=blocked:kind=permission"))
	if rec, ok := s.progStatus.reading(); !ok || rec.state != reportBlocked {
		t.Fatalf("the replay did not rebuild the record: %+v ok=%v", rec, ok)
	}
	if len(inputs(sink)) != 0 {
		t.Fatal("a replay typed something")
	}
}

func TestATerminalNeitherAnswersNorKeepsReports(t *testing.T) {
	s, sink, _ := reportingSeat(t, kindTerminal)
	s.output(osc7501("?"))
	s.output(osc7501("state=working"))
	time.Sleep(100 * time.Millisecond)
	if len(inputs(sink)) != 0 || len(s.progStatus.records) != 0 {
		t.Fatalf("a terminal answered %q and kept %d records", inputs(sink), len(s.progStatus.records))
	}
}

func TestASeatsViewAndStatusReadTheReportAndNoTextReachesTheLog(t *testing.T) {
	s, _, lines := reportingSeat(t, "")
	s.output(osc7501("state=blocked:kind=permission:app=claude-code:progress=30:msg=" + statusB64("SECRET-MESSAGE") +
		":title=" + statusB64("SECRET-TITLE")))
	view := s.view()
	if view.State != statePrompt || view.Reported == nil || view.Reported.Kind != "permission" ||
		view.Reported.Msg != "SECRET-MESSAGE" || view.Reported.Progress == nil || *view.Reported.Progress != 30 {
		t.Fatalf("view = state %s reported %+v", view.State, view.Reported)
	}
	if status := s.statusAs(5, nil); status.State != statePrompt || status.Reported == nil {
		t.Fatalf("status = state %s reported %+v", status.State, status.Reported)
	}
	encoded, _ := json.Marshal(view)
	if !strings.Contains(string(encoded), `"reported":{"state":"blocked"`) {
		t.Fatalf("the view JSON has no reported object: %s", encoded)
	}
	for _, line := range *lines {
		if strings.Contains(line, "SECRET") {
			t.Fatalf("a report's text reached the daemon log: %q", line)
		}
	}
}

func TestASeatWhoseProgramNeverReportsKeepsTheScreensReading(t *testing.T) {
	s, _, _ := reportingSeat(t, "")
	s.lastOutput = time.Now().Add(-time.Minute)
	view := s.view()
	if view.Reported != nil {
		t.Fatalf("a seat that never reported carries %+v", view.Reported)
	}
	if strings.Contains(fmt.Sprint(statusJSON(t, view)), `"reported"`) {
		t.Fatal("an absent report was written into the view")
	}
}

func statusJSON(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
