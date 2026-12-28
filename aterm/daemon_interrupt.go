package main

import (
	"errors"
	"fmt"
	"time"
)

// sendInterruptFeature is how a client knows the daemon reads `interrupt` on a send.
const sendInterruptFeature = "send-interrupt"

// interruptWait is how long a seat gets to leave the busy state after Esc. A seat
// reads busy for busyWindow after its last output, so this clears that with room.
var interruptWait = 8 * time.Second

// interruptSeat stops a busy seat's turn like Esc, for a role in clearRoles only.
// Refused on a prompt, which Esc would answer, and on Kai's draft.
func (d *daemon) interruptSeat(sender, s *ptySession) error {
	if !clearRoles[sender.role] {
		return withExit(exitUsage, fmt.Errorf("the %s role may not interrupt a session, only the director does", sender.role))
	}
	view := s.view()
	switch held := s.operatorHold(time.Now()); {
	case view.State == statePrompt:
		return withExit(exitUsage, fmt.Errorf("%s sits on a prompt, and Esc would answer it", s.name))
	case held != "":
		return withExit(exitUsage, fmt.Errorf("%s holds %s, which Esc could cut, so nothing was sent", s.name, held))
	case view.State != stateBusy:
		return nil
	}
	d.logf("interrupting session %s for %s", s.name, sender.name)
	return s.interrupt()
}

// interrupt types Esc into the session and waits for it to leave the busy state.
func (s *ptySession) interrupt() error {
	if !s.deliverMu.TryLock() {
		return withExit(exitUsage, fmt.Errorf("a message is being typed into %s, so it was not interrupted, try again", s.name))
	}
	s.writeMu.Lock()
	err := s.writePTY([]byte{0x1b})
	s.writeMu.Unlock()
	s.deliverMu.Unlock()
	if err != nil {
		return err
	}
	deadline := time.Now().Add(interruptWait)
	for s.view().State == stateBusy {
		if time.Now().After(deadline) {
			return withExit(exitUsage, errors.New(s.name+" was sent Esc and is still busy, so nothing was sent. A plain send queues behind it"))
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}
