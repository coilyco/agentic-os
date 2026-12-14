package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// askDaemon is a daemon served over pipes, so a test can change its wait and
// stand a second one up over the same seats.
func askDaemon(t *testing.T, hold string) *daemon {
	t.Helper()
	d := newDaemon(func(string, ...any) {})
	d.holdDir = hold
	return d
}

func askPipe(t *testing.T, d *daemon) *conn {
	t.Helper()
	client, server := net.Pipe()
	go d.serveConn(newConn(server), peerStanding{pids: []int{os.Getpid()}})
	c := newConn(client)
	t.Cleanup(func() { _ = c.Close() })
	if err := c.write(frame{Type: "hello", Format: daemonFormat}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	nextFrame(t, c, "welcome")
	return c
}

// askSeat spawns a seat on d and gives its token.
func askSeat(t *testing.T, d *daemon) string {
	t.Helper()
	if _, err := askPipe(t, d).request(frame{
		Type: "spawn", Session: "eng-platform-beetle-ox", Role: "eng-platform", Identity: "Beetle-Ox",
		Argv: []string{"/bin/sh", "-c", "sleep 30"}, Env: os.Environ(), Cwd: "/",
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	return d.session("eng-platform-beetle-ox").token
}

func watching(t *testing.T, d *daemon) *conn {
	t.Helper()
	c := askPipe(t, d)
	if err := c.write(frame{Type: "subscribe", ID: "s", Channel: "sessions"}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return c
}

func soon(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never happened: %s", what)
		}
	}
}

// unseenAsk is the next question this client has not had. A subscribe that races
// an ask sends it twice, which a client merges by id.
func unseenAsk(t *testing.T, c *conn, seen map[string]bool) *choiceAsk {
	t.Helper()
	for {
		if ask := nextFrame(t, c, "ask").Ask; !seen[ask.ID] {
			seen[ask.ID] = true
			return ask
		}
	}
}

// lateAnswers is what the daemon has armed to type into a seat.
func lateAnswers(d *daemon) []seatTimer {
	var out []seatTimer
	for _, held := range d.timers.snapshot() {
		if held.Answer != "" {
			out = append(out, held)
		}
	}
	return out
}

func answerWith(t *testing.T, d *daemon, askID string, pick int) {
	t.Helper()
	reply, err := askPipe(t, d).request(frame{Type: "answer", AskID: askID, Picks: []int{pick}})
	if err != nil {
		t.Fatalf("answer: %v %+v", err, reply)
	}
}

func TestAQuestionStaysPendingAfterTheCallReturnsWaiting(t *testing.T) {
	d := askDaemon(t, testHoldDir(t))
	d.askWait = 200 * time.Millisecond
	t.Cleanup(d.endAll)
	token := askSeat(t, d)
	reply, err := askPipe(t, d).request(frame{Type: "ask", Token: token, Ask: &colors})
	if err != nil || reply.Answer == nil || reply.Answer.State != "waiting" || reply.Answer.AskID == "" {
		t.Fatalf("an unanswered ask should return waiting: %+v %v", reply.Answer, err)
	}
	pending := d.pendingAsks()
	if len(pending) != 1 || pending[0].ID != reply.Answer.AskID {
		t.Fatalf("the question should still be up: %+v", pending)
	}
	answerWith(t, d, pending[0].ID, 1)
	late := lateAnswers(d)
	if len(late) != 1 || late[0].Answer != reply.Answer.AskID {
		t.Fatalf("the answer should be armed for the seat: %+v", late)
	}
	typed := timerMessage(late[0], time.Now())
	if !strings.HasPrefix(typed, "[from treehouse answer-"+reply.Answer.AskID+"] ") || !strings.Contains(typed, `"Which color?": green`) {
		t.Fatalf("typed line: %q", typed)
	}
}

func TestAnAskerThatHangsUpKeepsItsQuestion(t *testing.T) {
	d := askDaemon(t, testHoldDir(t))
	t.Cleanup(d.endAll)
	token := askSeat(t, d)
	asker := askPipe(t, d)
	if err := asker.write(frame{Type: "ask", ID: "q", Token: token, Ask: &colors}); err != nil {
		t.Fatal(err)
	}
	soon(t, "the ask", func() bool { return len(d.pendingAsks()) == 1 })
	_ = asker.Close()
	id := d.pendingAsks()[0].ID
	soon(t, "the call let go", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.asks[id] != nil && d.asks[id].call == nil
	})
	answerWith(t, d, id, 0)
	if late := lateAnswers(d); len(late) != 1 || !strings.Contains(late[0].Prompt, `"Which color?": red`) {
		t.Fatalf("a hung-up asker should get the answer typed in: %+v", late)
	}
}

func TestAMultiQuestionCallShowsItsPositionAndAnswersAllAtOnce(t *testing.T) {
	d := askDaemon(t, testHoldDir(t))
	t.Cleanup(d.endAll)
	token := askSeat(t, d)
	client := watching(t, d)
	asker := askPipe(t, d)
	second := choiceAsk{Question: "Which size?", Options: []choiceOption{{Label: "small"}, {Label: "large"}}}
	if err := asker.write(frame{Type: "ask", ID: "q", Token: token, Asks: []choiceAsk{colors, second}}); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	first := unseenAsk(t, client, seen)
	if first.Position != 1 || first.Total != 2 {
		t.Fatalf("first of two: %+v", first)
	}
	answerWith(t, d, first.ID, 0)
	next := unseenAsk(t, client, seen)
	if next.Position != 2 || next.Total != 2 || next.Question != "Which size?" {
		t.Fatalf("second of two: %+v", next)
	}
	answerWith(t, d, next.ID, 1)
	got := nextFrame(t, asker, "answered").Answer
	if got.State != "answered" || got.AskID != first.ID || len(got.Answers) != 2 || got.Answers[1].Labels[0] != "large" {
		t.Fatalf("both answers at once: %+v", got)
	}
	if late := lateAnswers(d); len(late) != 0 {
		t.Fatalf("a waiting call is not also typed into: %+v", late)
	}
}

func TestOnlyTheAskingSeatWithdrawsAQuestion(t *testing.T) {
	d := askDaemon(t, testHoldDir(t))
	d.askWait = 100 * time.Millisecond
	t.Cleanup(d.endAll)
	token := askSeat(t, d)
	reply, err := askPipe(t, d).request(frame{Type: "ask", Token: token, Ask: &colors})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := askPipe(t, d).request(frame{Type: "withdraw_ask", Token: "forged"}); err == nil {
		t.Fatal("a forged token withdrew a question")
	}
	done, err := askPipe(t, d).request(frame{Type: "withdraw_ask", Token: token, AskID: reply.Answer.AskID})
	if err != nil || done.Text != "withdrew 1" || len(d.pendingAsks()) != 0 {
		t.Fatalf("withdraw: %+v %v", done, err)
	}
	if late := lateAnswers(d); len(late) != 0 {
		t.Fatalf("a seat is not told of what it withdrew itself: %+v", late)
	}
}

func TestADismissedWaitingQuestionTellsTheSeat(t *testing.T) {
	d := askDaemon(t, testHoldDir(t))
	d.askWait = 100 * time.Millisecond
	t.Cleanup(d.endAll)
	token := askSeat(t, d)
	reply, err := askPipe(t, d).request(frame{Type: "ask", Token: token, Ask: &colors})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := askPipe(t, d).request(frame{Type: "cancel_ask", AskID: reply.Answer.AskID}); err != nil {
		t.Fatal(err)
	}
	if late := lateAnswers(d); len(late) != 1 || !strings.Contains(late[0].Prompt, "dismissed your question") {
		t.Fatalf("the seat should hear its question was dismissed: %+v", late)
	}
}

func TestAPendingQuestionSurvivesADaemonRestartUnderTheSameID(t *testing.T) {
	hold := testHoldDir(t)
	path := filepath.Join(t.TempDir(), asksFile)
	first := askDaemon(t, hold)
	first.loadAsks(path)
	token := askSeat(t, first)
	if err := askPipe(t, first).write(frame{Type: "ask", ID: "q", Token: token, Ask: &colors}); err != nil {
		t.Fatal(err)
	}
	soon(t, "the ask saved", func() bool {
		kept, _ := readAsks(path)
		return len(kept) == 1
	})
	id := first.pendingAsks()[0].ID
	first.letGoAll()

	second := askDaemon(t, hold)
	second.adoptHolders()
	t.Cleanup(func() {
		for _, adopted := range second.everySession() {
			adopted.end()
		}
	})
	second.loadAsks(path)
	pending := second.pendingAsks()
	if len(pending) != 1 || pending[0].ID != id || pending[0].Session != "eng-platform-beetle-ox" {
		t.Fatalf("the question should come back as it was: %+v", pending)
	}
	answerWith(t, second, id, 1)
	if late := lateAnswers(second); len(late) != 1 {
		t.Fatalf("the asking call died with the old daemon, so the answer is typed: %+v", late)
	}
}

func TestAReloadKeepsItsQuestionAndACloseEndsIt(t *testing.T) {
	for reason, want := range map[string]int{endedByReload: 1, endedByClose: 0} {
		d := askDaemon(t, testHoldDir(t))
		d.askWait = 100 * time.Millisecond
		t.Cleanup(d.endAll)
		token := askSeat(t, d)
		if _, err := askPipe(t, d).request(frame{Type: "ask", Token: token, Ask: &colors}); err != nil {
			t.Fatal(err)
		}
		seat := d.session("eng-platform-beetle-ox")
		if err := endUnlessHeld(seat, reason); err != nil {
			t.Fatal(err)
		}
		<-seat.forgotten
		if got := len(d.pendingAsks()); got != want {
			t.Errorf("%s: %d questions pending, want %d", reason, got, want)
		}
	}
}

func TestTheSeatsCallReturnsBothAnswersAndAGivenUpCallIsTypedInstead(t *testing.T) {
	seat, token := askingSeat(t)
	t.Setenv(sessionTokenEnv, token)
	client := subscribed(t)
	second := choiceAsk{Question: "Which size?", Options: []choiceOption{{Label: "small"}, {Label: "large"}}}
	got := make(chan choiceAnswer, 1)
	go func() {
		answer, err := askChoice(context.Background(), []choiceAsk{colors, second})
		if err != nil {
			answer.Reason = err.Error()
		}
		got <- answer
	}()
	seen := map[string]bool{}
	for _, pick := range []int{0, 1} {
		id := unseenAsk(t, client, seen).ID
		if err := client.write(frame{Type: "answer", ID: "a", AskID: id, Picks: []int{pick}}); err != nil {
			t.Fatal(err)
		}
	}
	answer := receive(t, got, "answer")
	if answer.State != "answered" || len(answer.Answers) != 2 || answer.Answers[1].Labels[0] != "large" {
		t.Fatalf("both answers: %+v", answer)
	}

	ctx, giveUp := context.WithCancel(context.Background())
	failed := make(chan error, 1)
	go func() {
		_, err := askChoice(ctx, []choiceAsk{colors})
		failed <- err
	}()
	id := unseenAsk(t, client, seen).ID
	giveUp()
	if err := receive(t, failed, "the call ending"); err == nil {
		t.Fatal("a cancelled call should end with an error")
	}
	// The question is still up, and its answer now goes into the seat's terminal.
	time.Sleep(200 * time.Millisecond)
	if err := client.write(frame{Type: "answer", ID: "b", AskID: id, Picks: []int{1}}); err != nil {
		t.Fatal(err)
	}
	seat.until("[from treehouse answer-" + id + "]")
}
