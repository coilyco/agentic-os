package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// lateAfter is the age past which a stamp says late, so its reader rechecks what
// the message says before acting on it. The client is told, never recomputes it.
const lateAfter = 5 * time.Minute

// The stamp's send time is UTC, with the date only when it is not today's.
const (
	sentClock     = "15:04Z"
	sentDateClock = "2006-01-02 15:04Z"
)

// sentPattern and agePattern are what stampAge writes, shared with peerStamp.
const (
	sentPattern = `(?:\d{4}-\d{2}-\d{2} )?\d{2}:\d{2}Z`
	agePattern  = `(?:<1m|[0-9dhm]+) ago`
)

var stampTail = regexp.MustCompile(`, sent ` + sentPattern + `, ` + agePattern + `(?:, late)?$`)

// stampAge writes send time and age into a line's envelope, replacing an earlier
// reading. A line with no envelope is Kai's own and is left alone.
func stampAge(line string, sent, now time.Time) string {
	if sent.IsZero() || !strings.HasPrefix(line, envelopeOpen) {
		return line
	}
	// No role, identity or page title can hold a `]`, so the first one closes the stamp.
	end := strings.IndexByte(line, ']')
	if end < 0 {
		return line
	}
	sent, now = sent.UTC(), now.UTC()
	layout := sentClock
	if sent.Format(time.DateOnly) != now.Format(time.DateOnly) {
		layout = sentDateClock
	}
	age := max(now.Sub(sent), 0)
	mark := ""
	if age > lateAfter {
		mark = ", late"
	}
	return fmt.Sprintf("%s, sent %s, %s ago%s%s",
		stampTail.ReplaceAllString(line[:end], ""), sent.Format(layout), ageText(age), mark, line[end:])
}

// ageText is an age in its two largest units, as 1d4h, 4h40m, 12m or <1m.
func ageText(age time.Duration) string {
	days, hours, minutes := int(age/(24*time.Hour)), int(age/time.Hour)%24, int(age/time.Minute)%60
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%dd%dh", days, hours)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	case hours > 0 && minutes > 0:
		return fmt.Sprintf("%dh%dm", hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	case minutes > 0:
		return fmt.Sprintf("%dm", minutes)
	}
	return "<1m"
}

// stampedSent reads a stamp's send time back as RFC3339, to the minute. A stamp
// with no date was sent the day it was typed, which delivered names.
func stampedSent(stamped, delivered string) string {
	if sent, err := time.Parse(sentDateClock, stamped); err == nil {
		return sent.Format(time.RFC3339)
	}
	clock, err := time.Parse(sentClock, stamped)
	if err != nil {
		return ""
	}
	at, err := time.Parse(time.RFC3339Nano, delivered)
	if err != nil {
		return ""
	}
	at = at.UTC()
	sent := time.Date(at.Year(), at.Month(), at.Day(), clock.Hour(), clock.Minute(), 0, 0, time.UTC)
	// Typed before midnight and taken after it. The hour allows a harness clock that trails.
	if sent.After(at.Add(time.Hour)) {
		sent = sent.AddDate(0, 0, -1)
	}
	return sent.Format(time.RFC3339)
}

// sentAt is when a message was sent. One kept by an older daemon has only the time
// this daemon took it.
func (m peerMessage) sentAt() time.Time {
	if m.SentAt.IsZero() {
		return m.Accepted
	}
	return m.SentAt
}

func (m inboxMessage) sentAt() time.Time {
	if m.SentAt.IsZero() {
		return m.Received
	}
	return m.SentAt
}

// restamp dates the line as it is about to be typed, so the age is the one the
// seat reads and not the one at send.
func (p *pendingSend) restamp(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.text = stampAge(p.text, p.msg.sentAt(), now)
}
