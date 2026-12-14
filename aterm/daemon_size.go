package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// ptySizeFeature says the daemon sizes a PTY from the attached clients' boxes and sends
// each one `size`. See the tooling-aterm-client skill, references/sizing.md.
const ptySizeFeature = "pty-size"

// clientSize is the box one client can show. A client that scales renders a
// larger PTY by panning, and one that does not would mis-wrap it.
type clientSize struct {
	rows, cols int
	scales     bool
}

// sizePolicy says whose box a PTY takes: `--pty-size` or ATERM_PTY_SIZE, read at start.
// See the tooling-aterm-client skill, references/sizing.md.
type sizePolicy string

const (
	// sizeLatest is the box of the client a person last typed in or focused, the tmux
	// window-size default since tmux 3.1. Until anyone has, it is the largest.
	sizeLatest sizePolicy = "latest"
	// sizeLargest is the largest box of any client.
	sizeLargest sizePolicy = "largest"
	// sizeSmallest is the smallest box of any client, so every client shows it whole.
	sizeSmallest sizePolicy = "smallest"

	ptySizeEnv = "ATERM_PTY_SIZE"
)

// parseSizePolicy reads a setting word. Empty is the default, latest.
func parseSizePolicy(word string) (sizePolicy, error) {
	switch policy := sizePolicy(strings.ToLower(strings.TrimSpace(word))); policy {
	case "":
		return sizeLatest, nil
	case sizeLatest, sizeLargest, sizeSmallest:
		return policy, nil
	}
	return "", fmt.Errorf("--pty-size is latest, largest or smallest, not %q", word)
}

// sizeState is what each attached client said it can show, and the size chosen.
type sizeState struct {
	mu       sync.Mutex
	reported map[*conn]clientSize
	// active orders the clients by when a person last typed or focused in one. A larger
	// number is later and a client missing from it has not been active (sizeLatest).
	active     map[*conn]uint64
	seq        uint64
	rows, cols int
}

// rawCap is the smallest box of the clients that cannot scale, zero when none.
func rawCap(reported map[*conn]clientSize) (capRows, capCols int) {
	for _, box := range reported {
		if box.scales {
			continue
		}
		if capRows == 0 || box.rows < capRows {
			capRows = box.rows
		}
		if capCols == 0 || box.cols < capCols {
			capCols = box.cols
		}
	}
	return capRows, capCols
}

// holdToRaw limits a size to the smallest client that cannot scale and would mis-wrap.
// Every policy but smallest, which already fits it, takes this.
func holdToRaw(reported map[*conn]clientSize, rows, cols int) (int, int) {
	capRows, capCols := rawCap(reported)
	if capRows > 0 {
		rows = min(rows, capRows)
	}
	if capCols > 0 {
		cols = min(cols, capCols)
	}
	return rows, cols
}

// chooseSize is the largest reported box, held to the smallest client that cannot scale.
func chooseSize(reported map[*conn]clientSize) (rows, cols int, ok bool) {
	for _, box := range reported {
		rows, cols = max(rows, box.rows), max(cols, box.cols)
	}
	rows, cols = holdToRaw(reported, rows, cols)
	return rows, cols, len(reported) > 0
}

// chooseSmallest is the smallest box any client reported.
func chooseSmallest(reported map[*conn]clientSize) (rows, cols int, ok bool) {
	for _, box := range reported {
		if rows == 0 || box.rows < rows {
			rows = box.rows
		}
		if cols == 0 || box.cols < cols {
			cols = box.cols
		}
	}
	return rows, cols, len(reported) > 0
}

// chooseLatest is the last active client's box, held to the smallest raw client.
// Attaching or resizing is not activity, and with nobody active it is the largest.
func chooseLatest(reported map[*conn]clientSize, active map[*conn]uint64) (rows, cols int, ok bool) {
	var latest *conn
	for c := range reported {
		if active[c] > active[latest] {
			latest = c
		}
	}
	if latest == nil {
		return chooseSize(reported)
	}
	rows, cols = holdToRaw(reported, reported[latest].rows, reported[latest].cols)
	return rows, cols, true
}

// choose is the size the policy gives for what the clients reported.
func (s *ptySession) choose() (rows, cols int, ok bool) {
	switch s.d.policy() {
	case sizeLargest:
		return chooseSize(s.size.reported)
	case sizeSmallest:
		return chooseSmallest(s.size.reported)
	}
	return chooseLatest(s.size.reported, s.size.active)
}

// touch records a person active in client c, which under sizeLatest makes its box the
// PTY's. Other policies ignore it, and the client already active returns at once.
func (s *ptySession) touch(c *conn) {
	if s.d.policy() != sizeLatest {
		return
	}
	s.size.mu.Lock()
	if _, shown := s.size.reported[c]; !shown || (s.size.seq > 0 && s.size.active[c] == s.size.seq) {
		s.size.mu.Unlock()
		return
	}
	if s.size.active == nil {
		s.size.active = map[*conn]uint64{}
	}
	s.size.seq++
	s.size.active[c] = s.size.seq
	s.size.mu.Unlock()
	s.refit()
}

// report records what client c can show and re-chooses the PTY size. A nil
// scales keeps what the client's attach said.
func (s *ptySession) report(c *conn, rows, cols int, scales *bool) {
	if rows <= 0 || cols <= 0 {
		return
	}
	s.size.mu.Lock()
	if s.size.reported == nil {
		s.size.reported = map[*conn]clientSize{}
	}
	scaling := s.size.reported[c].scales
	if scales != nil {
		scaling = *scales
	}
	s.size.reported[c] = clientSize{clampSize(rows, 24), clampSize(cols, 80), scaling}
	s.size.mu.Unlock()
	s.refit()
}

// refit applies the chosen size when it changed and tells every attached client.
func (s *ptySession) refit() { s.detachAll(s.resizePTY()) }

// resizePTY is refit under the size lock, and returns the clients it could not tell.
func (s *ptySession) resizePTY() []*conn {
	s.size.mu.Lock()
	defer s.size.mu.Unlock()
	rows, cols, ok := s.choose()
	if !ok || (rows == s.size.rows && cols == s.size.cols) {
		return nil
	}
	s.size.rows, s.size.cols = rows, cols
	// Held from before the program hears, so its redraw cannot overtake the size.
	s.stream.Lock()
	defer s.stream.Unlock()
	if s.holder != nil {
		_ = s.holder.write(frame{Type: "resize", Rows: rows, Cols: cols})
	}
	s.mu.Lock()
	if s.scr != nil {
		s.scr.resize(rows, cols)
	}
	s.sizes = s.sizes.add(max(s.outputOffset, s.replayEnd), rows, cols)
	clients := s.clientList()
	s.mu.Unlock()
	return writeTo(clients, frame{Type: "size", Session: s.name, Rows: rows, Cols: cols})
}

// repaintGap lets the program see the first size before it gets the second.
var repaintGap = 200 * time.Millisecond

// repaint has an adopted seat draw its whole screen again, since the holder's replay
// holds only the rows drawn lately (COI-4430).
func (s *ptySession) repaint() {
	defer s.d.guard("repaint")
	// Held across both, so a client's size cannot land between and be undone.
	s.size.mu.Lock()
	defer s.size.mu.Unlock()
	s.mu.Lock()
	var rows, cols int
	if s.scr != nil {
		rows, cols = s.scr.rows, s.scr.cols
	}
	s.mu.Unlock()
	if rows < 2 {
		return
	}
	_ = s.holder.write(frame{Type: "resize", Rows: rows - 1, Cols: cols})
	time.Sleep(repaintGap)
	_ = s.holder.write(frame{Type: "resize", Rows: rows, Cols: cols})
}

// sizeFrame is the size now chosen, for a client that just attached.
func (s *ptySession) sizeFrame() (frame, bool) {
	s.size.mu.Lock()
	defer s.size.mu.Unlock()
	return frame{Type: "size", Session: s.name, Rows: s.size.rows, Cols: s.size.cols}, s.size.rows > 0
}

// forgetSize drops a client that detached or went away, and re-chooses without it.
func (s *ptySession) forgetSize(c *conn) {
	s.size.mu.Lock()
	delete(s.size.reported, c)
	delete(s.size.active, c)
	s.size.mu.Unlock()
	s.refit()
}

// mayResize says whether a client's box counts toward a PTY's size.
func (d *daemon) mayResize(cl *client) bool { return !cl.remote || d.users.Unlocked(cl) }

// policy is the daemon's size policy, latest when none was set.
func (d *daemon) policy() sizePolicy {
	if d == nil || d.sizePolicy == "" {
		return sizeLatest
	}
	return d.sizePolicy
}
