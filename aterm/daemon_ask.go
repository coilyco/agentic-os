package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// defaultAskWait is how long an asking call blocks before it returns "waiting" and
// leaves the question pending. Under the 960s Codex gives a treehouse tool call.
const defaultAskWait = 15 * time.Minute

const maxChoiceOptions = 12

// askPendingFeature is how a client knows the daemon takes `asks`, keeps an
// unanswered question, and answers withdraw_ask.
const askPendingFeature = "ask-pending"

// dismissedReason is a person closing the card, which the asking seat is told of.
const dismissedReason = "a client dismissed it"

type choiceOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Preview     string `json:"preview,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// choiceAsk is a question a seat puts to whoever is at a client. The daemon
// stamps Session and From from the asker's token, like a peer message.
type choiceAsk struct {
	ID         string         `json:"id"`
	Session    string         `json:"session"`
	From       string         `json:"from"`
	Question   string         `json:"question"`
	Header     string         `json:"header,omitempty"`
	Options    []choiceOption `json:"options"`
	AllowOther bool           `json:"allow_other,omitempty"`
	Multi      bool           `json:"multi,omitempty"`
	Asked      time.Time      `json:"asked"`
	// Relay is set by send_user_question. CardSeat, the director whose pane points at the
	// question, is the daemon's stamp, never a caller's. Session stays the asker.
	Relay    bool   `json:"relay,omitempty"`
	CardSeat string `json:"card_seat,omitempty"`
	// Position counts from 1 to Total on a multi-question call, both absent on one.
	Position int `json:"position,omitempty"`
	Total    int `json:"total,omitempty"`
}

// choiceAnswer is how an ask stands: answered, cancelled, timed_out on a grant ask,
// or waiting, which leaves it pending.
type choiceAnswer struct {
	State  string   `json:"state"`
	Picks  []int    `json:"picks,omitempty"`
	Labels []string `json:"labels,omitempty"`
	Text   string   `json:"text,omitempty"`
	Reason string   `json:"reason,omitempty"`
	// GrantID is the record an approved grant ask minted. See grant.go.
	GrantID string `json:"grant_id,omitempty"`
	// CardSeat is the director that pointed at a relayed ask, empty when none did.
	CardSeat string `json:"card_seat,omitempty"`
	// AskID names the whole call, by its first question's id, for withdraw_ask.
	AskID string `json:"ask_id,omitempty"`
	// Answers is one entry for each question of the call answered so far.
	Answers []askedAnswer `json:"answers,omitempty"`
}

type askedAnswer struct {
	Question string   `json:"question"`
	Header   string   `json:"header"`
	Picks    []int    `json:"picks"`
	Labels   []string `json:"labels"`
	Text     string   `json:"text"`
	ShownOn  string   `json:"shown_on,omitempty"`
}

// pendingAsk is the question of one call that is showing now.
type pendingAsk struct {
	ask choiceAsk
	// batch is the first question's id, and next is what the call has still to show.
	batch   string
	next    []choiceAsk
	answers []askedAnswer
	// owner is the asking seat, followed across a relaunch as a timer is.
	owner seatTimer
	// call is the asking call still blocked here, nil once it returned or hung up.
	call *askCall
	// grant is set on an ask made for a grant, which mints on approval and, unlike
	// a question, ends with its call.
	grant *grantSpec
}

// askCall is a blocked asking call. Whoever takes it off its pendingAsk under mu
// owns it, so it hears one result or none.
type askCall struct {
	owner seatTimer
	done  chan askResult
	gone  chan struct{}
}

type askResult struct {
	answer choiceAnswer
	// late is the line to type into the seat when the call cannot take the answer.
	late string
}

func validateAsk(ask choiceAsk) error {
	switch {
	case strings.TrimSpace(ask.Question) == "":
		return errors.New("an ask needs a question")
	case len(ask.Options) == 0 && !ask.AllowOther:
		return errors.New("an ask needs options, or allow_other for free text")
	case len(ask.Options) > maxChoiceOptions:
		return fmt.Errorf("an ask takes at most %d options", maxChoiceOptions)
	}
	for index, option := range ask.Options {
		if strings.TrimSpace(option.Label) == "" {
			return fmt.Errorf("option %d has no label", index)
		}
	}
	return nil
}

// validateAnswer holds a client to what the ask offered.
func validateAnswer(ask choiceAsk, picks []int, text string) error {
	if !ask.Multi && len(picks) > 1 {
		return errors.New("this ask takes one pick")
	}
	if text != "" && !ask.AllowOther {
		return errors.New("this ask takes no free text")
	}
	if len(picks) == 0 && text == "" {
		return errors.New("an answer needs a pick or text")
	}
	for _, pick := range picks {
		if pick < 0 || pick >= len(ask.Options) {
			return fmt.Errorf("pick %d is not an option", pick)
		}
	}
	return nil
}

// ask registers the call's questions and shows the first.
func (d *daemon) ask(cl *client, message frame) error {
	asks := message.Asks
	if len(asks) == 0 && message.Ask != nil {
		asks = []choiceAsk{*message.Ask}
	}
	switch {
	case len(asks) == 0:
		return withExit(exitUsage, errors.New("an ask frame carries an ask"))
	case len(asks) > maxQuestionsPerCall:
		return withExit(exitUsage, fmt.Errorf("an ask takes at most %d questions", maxQuestionsPerCall))
	}
	for _, one := range asks {
		if err := validateAsk(one); err != nil {
			return withExit(exitUsage, err)
		}
	}
	return d.register(cl, message, asks, nil)
}

// register stamps the asker from its token and puts the question to every client.
func (d *daemon) register(cl *client, message frame, asks []choiceAsk, spec *grantSpec) error {
	asker := d.byToken(message.Token)
	if asker == nil {
		return withExit(exitUsage, errors.New("treehouse ask speaks for a session treehouse launched, and this token names no live one"))
	}
	if spec != nil {
		asks = []choiceAsk{spec.ask(asker.role + " " + asker.identity)}
	}
	asks = slices.Clone(asks)
	for index := range asks {
		one := &asks[index]
		one.ID, one.Session, one.From = randomID(6), asker.name, asker.role+" "+asker.identity
		one.Asked, one.CardSeat = time.Now().UTC(), ""
		one.Relay = one.Relay && spec == nil
		if one.Relay {
			one.CardSeat = d.directorFor(asker)
		}
		one.Position, one.Total = 0, 0
		if len(asks) > 1 {
			one.Position, one.Total = index+1, len(asks)
		}
	}
	owner := seatRef(asker)
	call := &askCall{owner: owner, done: make(chan askResult, 1), gone: make(chan struct{})}
	first := asks[0]
	d.mu.Lock()
	d.asks[first.ID] = &pendingAsk{ask: first, batch: first.ID, next: asks[1:], owner: owner, call: call, grant: spec}
	d.mu.Unlock()
	cl.asks = append(cl.asks, call)
	d.saveAsks()
	d.announce(first)
	go d.awaitAnswer(cl, message.ID, call, spec != nil)
	return nil
}

func (d *daemon) announce(ask choiceAsk) {
	d.broadcast(frame{Type: "ask", Ask: &ask})
	d.users.NotifyAsk(ask)
}

// awaitAnswer replies to a blocked call, and types the answer into the seat if the
// reply cannot be written.
func (d *daemon) awaitAnswer(cl *client, replyID string, call *askCall, grant bool) {
	defer d.guard("ask")
	expiry := time.AfterFunc(d.askWait, func() {
		defer d.guard("ask")
		d.expireCall(call)
	})
	defer expiry.Stop()
	select {
	case <-call.gone:
	case result := <-call.done:
		reply := frame{Type: "answered", ID: replyID, AskID: result.answer.AskID, Answer: &result.answer}
		if err := cl.c.write(reply); err != nil && !grant && result.late != "" {
			d.answerLater(call.owner, result.answer.AskID, result.late)
		}
	}
}

// expireCall is what a call hears once askWait passes. A grant ask ends there, and
// a question stays pending while the call is let go.
func (d *daemon) expireCall(call *askCall) {
	d.mu.Lock()
	var held *pendingAsk
	for _, pending := range d.asks {
		if pending.call == call {
			held = pending
		}
	}
	if held == nil {
		d.mu.Unlock()
		return
	}
	if held.grant != nil {
		id := held.ask.ID
		d.mu.Unlock()
		d.settle(id, choiceAnswer{State: "timed_out", Reason: "no answer within " + d.askWait.String()})
		return
	}
	held.call = nil
	waiting := choiceAnswer{State: "waiting", Reason: waitingNote(held.batch), AskID: held.batch,
		Answers: slices.Clone(held.answers), CardSeat: held.ask.CardSeat}
	d.mu.Unlock()
	call.done <- askResult{answer: waiting}
}

// waitingNote is what a seat reads when its call returns with the question still up.
func waitingNote(batch string) string {
	return "Still waiting, and nothing is lost: the question stays on the card until it is answered or " +
		"dismissed, or you take it back with withdraw_question. Do not ask it again. The answer will be " +
		"typed into your session as a line stamped [from treehouse answer-" + batch + "]. Carry on with " +
		"other work, or end your turn."
}

// hangUp lets go of the calls a closed connection was blocked in. Their questions
// stay pending, and a grant ask ends with its call.
func (d *daemon) hangUp(calls []*askCall) {
	d.mu.Lock()
	var grants []string
	for id, pending := range d.asks {
		switch {
		case pending.call == nil || !slices.Contains(calls, pending.call):
		case pending.grant != nil:
			grants = append(grants, id)
		default:
			close(pending.call.gone)
			pending.call = nil
		}
	}
	d.mu.Unlock()
	for _, id := range grants {
		d.settle(id, choiceAnswer{State: "cancelled", Reason: "the asking call ended"})
	}
}

// answer is a person's pick, so it takes the same guard as typing.
func (d *daemon) answer(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot answer an ask"); err != nil {
		return err
	}
	d.mu.Lock()
	var shown choiceAsk
	var grant *grantSpec
	pending := d.asks[message.AskID]
	if pending != nil {
		shown, grant = pending.ask, pending.grant
	}
	d.mu.Unlock()
	if pending == nil {
		return withExit(exitOffRoster, fmt.Errorf("no pending ask %q", message.AskID))
	}
	if err := validateAnswer(shown, message.Picks, message.Text); err != nil {
		return withExit(exitUsage, err)
	}
	labels := make([]string, 0, len(message.Picks))
	for _, pick := range message.Picks {
		labels = append(labels, shown.Options[pick].Label)
	}
	answer := choiceAnswer{State: "answered", Picks: message.Picks, Labels: labels, Text: message.Text}
	// The grant is minted here, past the typing guard above, and before the settle
	// so the asker's answer carries the id. Option 0 of a grant ask is Approve.
	var minted string
	if grant != nil && slices.Contains(message.Picks, 0) {
		record := d.grants.mint(*grant, shown.From, shown.ID)
		minted, answer.GrantID = record.ID, record.ID
	}
	if !d.settle(message.AskID, answer) {
		if minted != "" {
			d.grants.revoke(minted)
		}
		return withExit(exitOffRoster, fmt.Errorf("ask %q was already settled", message.AskID))
	}
	return cl.c.write(frame{Type: "asked", ID: message.ID, AskID: message.AskID, State: "answered", Picks: answer.Picks, Text: answer.Text})
}

// settle ends the question showing, once. It shows the call's next one, or reports
// to the asking call, or to the seat when no call is waiting.
func (d *daemon) settle(id string, answer choiceAnswer) bool {
	d.mu.Lock()
	pending := d.asks[id]
	if pending == nil {
		d.mu.Unlock()
		return false
	}
	delete(d.asks, id)
	shown := pending.ask
	answer.CardSeat = shown.CardSeat
	answers := slices.Clone(pending.answers)
	more := false
	var following choiceAsk
	if answer.State == "answered" {
		answers = append(answers, askedAnswer{Question: shown.Question, Header: shown.Header,
			Picks: answer.Picks, Labels: answer.Labels, Text: answer.Text, ShownOn: shown.CardSeat})
		if len(pending.next) > 0 {
			more, following = true, pending.next[0]
			following.CardSeat, following.Asked = shown.CardSeat, time.Now().UTC()
			d.asks[following.ID] = &pendingAsk{ask: following, batch: pending.batch, next: pending.next[1:],
				answers: answers, owner: pending.owner, call: pending.call}
		}
	}
	d.mu.Unlock()
	d.broadcast(frame{Type: "asked", AskID: id, State: answer.State, Picks: answer.Picks, Text: answer.Text})
	d.tellDirector(shown, answer)
	if more {
		d.saveAsks()
		d.announce(following)
		return true
	}
	answer.AskID, answer.Answers = pending.batch, answers
	result := askResult{answer: answer}
	if pending.grant == nil {
		result.late = lateLine(shown, answer)
	}
	switch {
	case pending.call != nil:
		pending.call.done <- result
	case result.late != "":
		d.answerLater(pending.owner, pending.batch, result.late)
	}
	d.saveAsks()
	return true
}

// lateLine is what a seat reads when its question ends with no call waiting. It is
// empty for an end the seat caused itself.
func lateLine(shown choiceAsk, answer choiceAnswer) string {
	given := make([]string, 0, len(answer.Answers))
	for _, one := range answer.Answers {
		given = append(given, fmt.Sprintf("%q: %s", oneLine(one.Question, 160), givenText(one.Labels, one.Text)))
	}
	switch {
	case answer.State == "answered":
		return "The operator answered your question. " + strings.Join(given, " // ")
	case answer.Reason != dismissedReason:
		return ""
	}
	line := fmt.Sprintf("The operator dismissed your question %q without answering it.", oneLine(shown.Question, 160))
	if len(given) > 0 {
		line += " Answered before that: " + strings.Join(given, " // ")
	}
	return line
}

// givenText is one answer on one line, the typed part marked as typed.
func givenText(labels []string, text string) string {
	given := slices.Clone(labels)
	if text != "" {
		given = append(given, "typed: "+strings.Join(strings.Fields(text), " "))
	}
	return strings.Join(given, ", ")
}

// settleWhere cancels every pending ask that matches, for an asker that left.
func (d *daemon) settleWhere(match func(choiceAsk) bool, reason string) {
	d.mu.Lock()
	var ids []string
	for id, pending := range d.asks {
		if match(pending.ask) {
			ids = append(ids, id)
		}
	}
	d.mu.Unlock()
	for _, id := range ids {
		d.settle(id, choiceAnswer{State: "cancelled", Reason: reason})
	}
}

// withdraw takes back the asking seat's own pending questions, one call or all.
func (d *daemon) withdraw(cl *client, message frame) error {
	seat := d.byToken(message.Token)
	if seat == nil {
		return withExit(exitUsage, errors.New("the token names no live session, and only the asking seat withdraws a question"))
	}
	d.mu.Lock()
	held := make([]pendingAsk, 0, len(d.asks))
	for _, pending := range d.asks {
		held = append(held, *pending)
	}
	d.mu.Unlock()
	count := 0
	for _, pending := range held {
		named := message.AskID == "" || message.AskID == pending.batch || message.AskID == pending.ask.ID
		if pending.grant != nil || !named || !pending.owner.follows(seat) {
			continue
		}
		if d.settle(pending.ask.ID, choiceAnswer{State: "cancelled", Reason: "the asking seat withdrew it"}) {
			count++
		}
	}
	if count == 0 {
		return withExit(exitOffRoster, fmt.Errorf("this seat has no pending question %s", message.AskID))
	}
	return cl.c.write(frame{Type: "asked", ID: message.ID, AskID: message.AskID, State: "cancelled",
		Text: fmt.Sprintf("withdrew %d", count)})
}

// pendingAsks is what a client joining late replays, oldest first.
func (d *daemon) pendingAsks() []choiceAsk {
	d.mu.Lock()
	asks := make([]choiceAsk, 0, len(d.asks))
	for _, pending := range d.asks {
		asks = append(asks, pending.ask)
	}
	d.mu.Unlock()
	slices.SortFunc(asks, func(a, b choiceAsk) int { return a.Asked.Compare(b.Asked) })
	return asks
}

// grantRequest puts a structured grant to Kai. The question is rendered from the
// spec, so the seat cannot show one thing and bind another.
func (d *daemon) grantRequest(cl *client, message frame) error {
	if message.Grant == nil {
		return withExit(exitUsage, errors.New("a grant_request frame carries a grant"))
	}
	spec := *message.Grant
	if err := spec.normalize(); err != nil {
		return withExit(exitUsage, err)
	}
	return d.register(cl, message, nil, &spec)
}

// grantCheck is a gate asking whether a grant covers what it is about to do. The
// presenting role comes from the token, never from the frame.
func (d *daemon) grantCheck(cl *client, message frame) error {
	verdict := grantVerdict{Reason: "unknown_seat"}
	if message.Check != nil {
		check := *message.Check
		check.Role = ""
		if seat := d.byToken(message.Token); seat != nil {
			check.Role = seat.role
			verdict = d.grants.check(check)
		}
	}
	return cl.c.write(frame{Type: "grant_verdict", ID: message.ID, Verdict: &verdict})
}
