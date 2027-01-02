package main

import (
	"errors"
	"time"
)

// autoResumeFeature tells a client the daemon answers an auto_resume frame and reports
// auto_resume on each session (COI-4042).
const autoResumeFeature = "auto-resume"

// resumeWord is what a resumed seat is sent, the one word a person types to it.
const resumeWord = "continue"

// resumeDue is whether an opted-in seat sends its resume now. An unreadable reset is no
// event, and a menu still up is the dismissal's to close first.
func resumeDue(on bool, view *limitView, firedFor time.Time) bool {
	if !on || view == nil || !view.Over || view.Card || view.Until == nil {
		return false
	}
	return !view.Until.Equal(firedFor)
}

// autoResume sends the resume through the same queue a composer send takes, so a draft
// in progress and a held screen hold it exactly as they hold a person's message.
func (d *daemon) autoResume(s *ptySession, now time.Time) {
	s.mu.Lock()
	if !s.autoResume || s.scr == nil {
		s.mu.Unlock()
		return
	}
	view := s.limitNow(now, s.stateNow, s.scr.text())
	if !resumeDue(s.autoResume, view, s.resumedFor) {
		s.mu.Unlock()
		return
	}
	s.resumedFor = *view.Until
	s.mu.Unlock()
	// Before the send, so a restart between the two never resumes this event twice.
	s.saveMail()
	s.enqueue(resumePending(d, s, now))
	d.logf("%s's usage limit is over, so it was sent %q", s.name, resumeWord)
}

func resumePending(d *daemon, s *ptySession, now time.Time) *pendingSend {
	p := &pendingSend{
		msg:   peerMessage{ID: "resume-" + randomID(6), From: "auto-resume", Target: s.name, Accepted: now.UTC()},
		text:  resumeWord,
		done:  make(chan struct{}),
		d:     d,
		human: true,
	}
	p.shown, p.cut = bodyHead(resumeWord)
	return p
}

// autoResumeFrame sets a seat's opt-in. It types for the operator later, so it takes the
// same typing gate a compose does.
func (d *daemon) autoResumeFrame(cl *client, message frame) error {
	s := d.session(message.Session)
	if s == nil || s.kind == kindTerminal {
		return withReason(reasonSessionUnknown, errors.New("no seat is named "+message.Session))
	}
	if message.AutoResume == nil {
		return withExit(exitUsage, errors.New("auto_resume takes on: true or false"))
	}
	if !cl.owned[s.name] {
		if err := d.typingRefusal(cl, "a process inside a treehouse session cannot set a seat to resume itself"); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.autoResume = *message.AutoResume
	s.resumedFor = time.Time{}
	// A limit already over when the switch goes on is not a flip, so it stays the one-tap's.
	if s.autoResume && s.scr != nil {
		if view := s.limitNow(time.Now(), s.stateNow, s.scr.text()); view != nil && view.Over && view.Until != nil {
			s.resumedFor = *view.Until
		}
	}
	s.mu.Unlock()
	s.saveMail()
	d.pushSessions()
	return cl.c.write(frame{Type: "auto_resume", ID: message.ID, Session: s.name, AutoResume: message.AutoResume})
}
