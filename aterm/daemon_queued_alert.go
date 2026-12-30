package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Mail queued behind a card reaches no seat, so the operator hears of it, and again
// while it waits (COI-4917, references/seat-state.md).

// sendAlertFeature is how a client knows the daemon reads `urgent` and `deadline`.
const sendAlertFeature = "send-alert"

var (
	// alertSettle keeps a card a person answers at once quiet, and lands after the card's
	// own push, whose tag the summary then replaces.
	alertSettle = 15 * time.Second
	// alertGaps spaces the repeats, the last one recurring.
	alertGaps = []time.Duration{10 * time.Minute, 30 * time.Minute, time.Hour}
)

const maxAlertSenders = 2

// queueAlert is what this wait has alerted so far.
type queueAlert struct {
	at      time.Time
	repeats int
	// pressed is the newest urgent or dated message already alerted.
	pressed time.Time
}

// queuedMail is the peer messages waiting on a seat. A pressing one is urgent or dated.
type queuedMail struct {
	count, urgent int
	newest        time.Time
	due           time.Time
	from          []string
}

func summarizeQueue(queue []*pendingSend) queuedMail {
	var mail queuedMail
	for _, p := range queue {
		if p.human {
			continue
		}
		message := p.snapshot()
		mail.count++
		if message.Urgent {
			mail.urgent++
		}
		if message.Deadline != nil && (mail.due.IsZero() || message.Deadline.Before(mail.due)) {
			mail.due = *message.Deadline
		}
		if (message.Urgent || message.Deadline != nil) && message.Accepted.After(mail.newest) {
			mail.newest = message.Accepted
		}
		_, name, found := strings.Cut(message.From, " ")
		if !found {
			name = message.From
		}
		if !slices.Contains(mail.from, name) {
			mail.from = append(mail.from, name)
		}
	}
	return mail
}

// alertBody leads with the deadline, since a lock screen cuts from the end.
func alertBody(mail queuedMail, waited time.Duration, now time.Time) string {
	parts := []string{}
	if !mail.due.IsZero() {
		due, layout := mail.due.UTC(), "15:04Z"
		if due.Format(time.DateOnly) != now.UTC().Format(time.DateOnly) {
			layout = "Jan 2 15:04Z"
		}
		line := "Deadline " + due.Format(layout)
		if !due.After(now) {
			line += " passed"
		}
		parts = append(parts, line+".")
	}
	queued := fmt.Sprintf("%d queued", mail.count)
	if mail.urgent > 0 {
		queued += fmt.Sprintf(", %d urgent", mail.urgent)
	}
	from := strings.Join(mail.from[:min(len(mail.from), maxAlertSenders)], ", ")
	if more := len(mail.from) - maxAlertSenders; more > 0 {
		from += fmt.Sprintf(" +%d", more)
	}
	parts = append(parts, queued+", from "+from+".",
		"Card up "+strings.TrimSuffix(waited.Round(time.Minute).String(), "0s")+".")
	return cleanLine(strings.Join(parts, " "), maxNotifyBody)
}

// queuedAlert is the title and body due for s now, empty while none is. Ordinary mail
// alerts a coordinator only, after a gap, since its card already pushed once.
func (d *daemon) queuedAlert(s *ptySession, now time.Time) (string, string) {
	s.mu.Lock()
	if s.stateNow != statePrompt {
		s.alert = queueAlert{}
		s.mu.Unlock()
		return "", ""
	}
	since, typed, told, queue := s.stateSince, s.lastInput, s.alert, slices.Clone(s.pending)
	s.mu.Unlock()

	mail := summarizeQueue(queue)
	// Someone typing there has it already.
	if mail.count == 0 || now.Sub(since) < alertSettle || now.Sub(typed) < heldGrace {
		return "", ""
	}
	pressing := !mail.newest.IsZero()
	if mail.newest.After(told.pressed) {
		told.pressed = mail.newest
	} else {
		last := told.at
		if last.IsZero() {
			last = since
		}
		if now.Sub(last) < alertGaps[min(told.repeats, len(alertGaps)-1)] || (!pressing && !d.mayPing(s.role)) {
			return "", ""
		}
		told.repeats++
	}
	told.at = now
	s.mu.Lock()
	s.alert = told
	s.mu.Unlock()
	who := s.identity
	if who == "" {
		who = s.name
	}
	return cleanLine(who+" is waiting at a card", maxNotifyTitle), alertBody(mail, now.Sub(since), now)
}

// alertQueued sends what is due for s the way a notify goes, so a tap opens the seat.
func (d *daemon) alertQueued(s *ptySession, now time.Time) {
	title, body := d.queuedAlert(s, now)
	if title == "" {
		return
	}
	_, delivered := d.ping(s, title, body, "", notifyAsk{Needs: true})
	d.logf("alerted for %s, which holds mail at a card (%d attached clients): %s", s.name, delivered, body)
}
