package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// menusFeature is how a client knows the daemon pushes seat menus on the `menus`
// channel and takes menu_answer, menu_preview and menu_cancel (aterm-client choices.md).
const menusFeature = "menus"

// menuKeyGap is the wait between the chunks of one answer, so the harness redraws
// between keys. It is the gap the client used when it typed them itself.
const menuKeyGap = 150 * time.Millisecond

// clone is a copy no later reading of the screen can change under a writer.
func (m *menu) clone() *menu {
	copied := *m
	copied.Options = make([]menuOption, len(m.Options))
	for at, option := range m.Options {
		if option.Checked != nil {
			checked := *option.Checked
			option.Checked = &checked
		}
		if option.Number != nil {
			number := *option.Number
			option.Number = &number
		}
		if option.Preview != nil {
			preview := *option.Preview
			option.Preview = &preview
		}
		copied.Options[at] = option
	}
	return &copied
}

func countedMenu(text string) string { return menuDigits.ReplaceAllString(text, "#") }

// sameRows is whether two readings have the same rows, leaving out the typed row, which
// stops reading as one once it holds text. A ticked box is state, not a row.
func sameRows(shown, found *menu) bool {
	if len(shown.Options) != len(found.Options) {
		return false
	}
	for at, option := range shown.Options {
		now := found.Options[at]
		if option.FreeText || now.FreeText {
			continue
		}
		if countedMenu(option.Label) != countedMenu(now.Label) || countedMenu(option.Description) != countedMenu(now.Description) {
			return false
		}
	}
	return true
}

// clippedMenu is part as whole with its start cut off by the screen's top edge.
func clippedMenu(whole, part string) bool {
	return runeLen(part) < runeLen(whole) && strings.HasSuffix(countedMenu(whole), countedMenu(part))
}

// sameMenu is whether found is another reading of the menu shown, not a new one. A tall
// dialog's top rows come and go, and two headers are two questions. Ports sameCard.
func sameMenu(shown, found *menu) bool {
	if !sameRows(shown, found) || shown.Hidden > 0 || found.Hidden > 0 {
		return false
	}
	if shown.Header == found.Header {
		return countedMenu(shown.Question) == countedMenu(found.Question)
	}
	if shown.Header != "" && found.Header != "" {
		return false
	}
	return countedMenu(shown.Question) == countedMenu(found.Question) || clippedMenu(shown.Question, found.Question) || clippedMenu(found.Question, shown.Question)
}

// followMenu takes the new reading of the same menu in place and keeps the text the
// screen lost. It says whether anything moved.
func followMenu(shown, found *menu) bool {
	moved := shown.Cursor != found.Cursor
	shown.Cursor = found.Cursor
	for at := range shown.Options {
		now := found.Options[at]
		if (shown.Options[at].Checked == nil) != (now.Checked == nil) || (now.Checked != nil && *shown.Options[at].Checked != *now.Checked) {
			moved = true
		}
		if (shown.Options[at].Preview == nil) != (now.Preview == nil) || (now.Preview != nil && *shown.Options[at].Preview != *now.Preview) {
			moved = true
		}
		if shown.Options[at].FreeText && shown.Options[at].Label != now.Label {
			moved = true
		}
		shown.Options[at].Checked, shown.Options[at].Preview, shown.Options[at].Label = now.Checked, now.Preview, now.Label
	}
	if found.Header != "" && shown.Header != found.Header {
		shown.Header, moved = found.Header, true
	}
	if shown.Question != found.Question && !clippedMenu(shown.Question, found.Question) {
		shown.Question, moved = found.Question, true
	}
	return moved
}

// readMenuLocked reads the seat's menu off the screen it was just sampled on, and says
// what changed as frames for the caller to push after it unlocks. Caller holds mu.
func (s *ptySession) readMenuLocked(lines []string) []frame {
	var found *menu
	if s.stateNow == statePrompt {
		found = detectMenu(lines)
	}
	shown := s.menuNow
	switch {
	case found == nil && shown == nil:
		return nil
	case found == nil:
		return s.dropMenuLocked()
	case shown == nil:
		return []frame{s.openMenuLocked(found)}
	case sameMenu(shown, found):
		if !followMenu(shown, found) {
			return nil
		}
		return []frame{{Type: "menu_change", Session: s.name, MenuID: s.menuID, Menu: shown.clone()}}
	}
	return append(s.dropMenuLocked(), s.openMenuLocked(found))
}

func (s *ptySession) openMenuLocked(found *menu) frame {
	s.menuSeq++
	s.menuNow, s.menuID = found, fmt.Sprintf("m%d", s.menuSeq)
	return frame{Type: "menu", Session: s.name, MenuID: s.menuID, Menu: found.clone()}
}

func (s *ptySession) dropMenuLocked() []frame {
	if s.menuNow == nil {
		return nil
	}
	gone := frame{Type: "menu_clear", Session: s.name, MenuID: s.menuID}
	s.menuNow, s.menuID = nil, ""
	return []frame{gone}
}

// pushMenus offers each frame to every client on the menus channel. A full outbox
// drops the client, as broadcast does.
func (d *daemon) pushMenus(frames []frame) {
	if d == nil || len(frames) == 0 {
		return
	}
	d.mu.Lock()
	watchers := make([]*conn, 0, len(d.menuWatchers))
	for c := range d.menuWatchers {
		watchers = append(watchers, c)
	}
	d.mu.Unlock()
	for _, c := range watchers {
		for _, message := range frames {
			if !c.offer(message) {
				d.mu.Lock()
				delete(d.menuWatchers, c)
				d.mu.Unlock()
				c.closeFor("its outbox of menu frames was full, so its reader had stalled")
				break
			}
		}
	}
}

// watchMenus subscribes a client to every seat's menu and replays the ones showing.
func (d *daemon) watchMenus(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot read other seats' menus"); err != nil {
		return err
	}
	// Registered before the ack, as watchMedia is. A menu that opens meanwhile may arrive
	// twice, and a client keys by session and menu id.
	d.mu.Lock()
	if d.menuWatchers == nil {
		d.menuWatchers = map[*conn]*client{}
	}
	d.menuWatchers[cl.c] = cl
	sessions := make([]*ptySession, 0, len(d.sessions))
	for _, s := range d.sessions {
		sessions = append(sessions, s)
	}
	d.mu.Unlock()
	if err := cl.c.write(frame{Type: "subscribed", ID: message.ID, Channel: "menus"}); err != nil {
		d.mu.Lock()
		delete(d.menuWatchers, cl.c)
		d.mu.Unlock()
		return err
	}
	slices.SortFunc(sessions, func(a, b *ptySession) int { return strings.Compare(a.name, b.name) })
	for _, s := range sessions {
		s.mu.Lock()
		var showing *frame
		if s.menuNow != nil {
			showing = &frame{Type: "menu", Session: s.name, MenuID: s.menuID, Menu: s.menuNow.clone()}
		}
		s.mu.Unlock()
		if showing != nil {
			if err := cl.c.write(*showing); err != nil {
				return err
			}
		}
	}
	return nil
}

// menuAnswer types the keys that answer a seat's menu. The keys come from the daemon's
// own reading of the screen, so a client names a pick and never a key (COI-5892).
func (d *daemon) menuAnswer(cl *client, message frame) error {
	return d.menuKeys(cl, message, "answer", func(m *menu) ([]string, error) {
		if !m.Multi && len(message.Picks) != 1 {
			return nil, errors.New("this menu takes one pick")
		}
		typed := false
		for _, pick := range message.Picks {
			if pick < 0 || pick >= len(m.Options) {
				return nil, fmt.Errorf("pick %d is not one of the menu's %d rows", pick, len(m.Options))
			}
			if m.Multi && m.Options[pick].Checked == nil {
				return nil, fmt.Errorf("row %d has no box to tick", pick)
			}
			typed = typed || m.Options[pick].FreeText
		}
		if message.Text != "" && !typed {
			return nil, errors.New("text goes with the menu's typed row, and none was picked")
		}
		if message.Note != "" && (m.Multi || !m.takesNote(message.Picks[0])) {
			return nil, errors.New("this row takes no note")
		}
		for _, field := range []string{message.Text, message.Note} {
			if strings.ContainsFunc(field, func(r rune) bool { return r < ' ' || r == 0x7f }) {
				return nil, errors.New("typed text carries no control characters")
			}
		}
		var chunks []string
		if m.Multi {
			chunks = m.keysForPicks(message.Picks, message.Text)
		} else {
			chunks = m.keysFor(message.Picks[0], message.Text, message.Note)
		}
		return chunks, nil
	})
}

// menuPreview moves the highlight onto a row, answering nothing.
func (d *daemon) menuPreview(cl *client, message frame) error {
	return d.menuKeys(cl, message, "preview", func(m *menu) ([]string, error) {
		if len(message.Picks) != 1 || message.Picks[0] < 0 || message.Picks[0] >= len(m.Options) {
			return nil, errors.New("a preview names one row of the menu")
		}
		return m.keysToPreview(message.Picks[0]), nil
	})
}

// menuCancel closes a menu that takes Esc.
func (d *daemon) menuCancel(cl *client, message frame) error {
	return d.menuKeys(cl, message, "cancel", func(m *menu) ([]string, error) {
		if !m.Cancellable {
			return nil, errors.New("this menu does not take Esc")
		}
		return []string{keyEscape}, nil
	})
}

// menuKeys is the path all three share: the guard, the seat's menu by its id, the keys
// for it, and the typing, which runs on after this returns and ends in menu_result.
func (d *daemon) menuKeys(cl *client, message frame, what string, keysOf func(*menu) ([]string, error)) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot answer a menu"); err != nil {
		return err
	}
	s := d.session(message.Session)
	if s == nil {
		return withExit(exitOffRoster, fmt.Errorf("no live session named %q", message.Session))
	}
	result := func(state string) error {
		return cl.c.write(frame{Type: "menu_result", ID: message.ID, Session: s.name, MenuID: message.MenuID, State: state})
	}
	s.mu.Lock()
	var shown *menu
	if s.menuNow != nil && s.menuID == message.MenuID {
		shown = s.menuNow.clone()
	}
	busy := s.menuTyping
	s.mu.Unlock()
	if shown == nil {
		return result("menu_gone")
	}
	if busy {
		return result("busy")
	}
	chunks, err := keysOf(shown)
	if err != nil {
		return withExit(exitUsage, err)
	}
	if len(chunks) == 0 {
		return withExit(exitUsage, fmt.Errorf("the screen does not show where the highlight is, so no key can %s it", what))
	}
	s.mu.Lock()
	if s.menuTyping {
		s.mu.Unlock()
		return result("busy")
	}
	s.menuTyping = true
	s.mu.Unlock()
	go func() {
		defer d.guard("menu keys")
		state := s.typeMenuKeys(message.MenuID, chunks)
		s.mu.Lock()
		s.menuTyping = false
		s.mu.Unlock()
		_ = result(state)
	}()
	return nil
}

// typeMenuKeys types the chunks one gap apart and stops the moment the menu is not the
// one the keys were made for, since a key meant for one menu answers another wrongly.
func (s *ptySession) typeMenuKeys(id string, chunks []string) string {
	for at, chunk := range chunks {
		if at > 0 {
			select {
			case <-s.done:
				return "ended"
			case <-time.After(menuKeyGap):
			}
		}
		s.mu.Lock()
		still := s.menuNow != nil && s.menuID == id
		s.mu.Unlock()
		if !still {
			if at == 0 {
				return "menu_gone"
			}
			return "interrupted"
		}
		if err := s.typeInput([]byte(chunk)); err != nil {
			return "failed"
		}
	}
	return "sent"
}
