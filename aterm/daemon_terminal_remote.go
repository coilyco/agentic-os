package main

import "time"

// remoteTerminalWindow is how long a user-verified passkey assertion lets a remote
// device open a shell. An open shell outlives it (COI-6224, Kai 2026-12-28).
const remoteTerminalWindow = 5 * time.Minute

// remoteProofAge is the age of the connection's user-verified passkey assertion and
// whether it is inside the window. A local peer has no proof to age and is not asked.
func remoteProofAge(cl *client, now time.Time) (time.Duration, bool) {
	if cl.passkeyAt.IsZero() {
		return 0, false
	}
	age := max(now.Sub(cl.passkeyAt), 0)
	return age, cl.asserted && age <= remoteTerminalWindow
}

// auditRemoteTerminal logs time, device, seat beside and assertion age, never a
// credential. The label is quoted because the client chose it.
func (d *daemon) auditRemoteTerminal(cl *client, message frame, s *ptySession, age time.Duration) {
	d.logf("remote terminal opened: at=%s device=%s beside=%q shell=%s assertion_age=%s",
		time.Now().UTC().Format(time.RFC3339), cl.deviceName(), message.Label, s.name, age.Round(time.Second))
}
