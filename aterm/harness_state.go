package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What a harness shows its user and not its transcript: warnings (COI-4107) and the
// settings its chrome reads out (COI-4108). See references/seat-state.md.

const (
	// noticesFeature is how a client knows a view carries `notices` and the daemon
	// answers dismiss_notice.
	noticesFeature = "notices"
	// harnessFeature is how a client knows a view carries `harness`.
	harnessFeature = "harness"
	// maxNotices caps one seat's open warnings, so a screen gone wrong cannot flood a view.
	maxNotices = 8
)

// noticeView is one warning a harness printed for its user, held until Kai dismisses it
// or the screen shows it gone.
type noticeView struct {
	Text  string    `json:"text"`
	Since time.Time `json:"since"`
}

// harnessView is the seat's own permission mode, model and effort. An absent field is
// one no source read, and a client shows it as unknown.
type harnessView struct {
	Mode   string `json:"mode,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// reading is one value and when its source said so.
type reading struct {
	value string
	at    time.Time
}

// newer is whichever reading is later, b on a tie.
func newer(a, b reading) reading {
	if a.value == "" || (b.value != "" && !b.at.Before(a.at)) {
		return b
	}
	return a
}

// claudeNoticeLine is a warning claude prints at column 0 under ⚠. A reply starts at ⏺
// or ● and indents the rest, so column 0 is the harness's own.
var claudeNoticeLine = regexp.MustCompile(`^⚠\s+(\S.*?)\s*$`)

// claudeBanner is the welcome box's first line. Notices print under it, so while it is on
// screen everything printed after it is too, and a notice not there has cleared.
var claudeBanner = regexp.MustCompile(`Claude Code v\d`)

// harnessNotices are the warnings a seat's screen shows, in screen order, and whether the
// screen reaches back to the start of the session so an absent notice has cleared.
func harnessNotices(seat string, lines []string) ([]string, bool) {
	if reader, ok := capability[noticeReader](seat); ok {
		return reader.notices(lines)
	}
	return nil, false
}

// claudeNotices is harnessNotices for claude's screen.
func claudeNotices(lines []string) ([]string, bool) {
	var found []string
	whole := false
	for _, line := range lines {
		if claudeBanner.MatchString(line) {
			whole = true
		}
		if match := claudeNoticeLine.FindStringSubmatch(line); match != nil && !slices.Contains(found, match[1]) {
			found = append(found, match[1])
		}
	}
	return found, whole
}

// noticeState is a seat's open notices and the texts Kai dismissed, quiet until they
// clear and come back.
type noticeState struct {
	open      []noticeView
	dismissed map[string]bool
}

// observe folds one screen into the open notices and says whether they changed.
func (n *noticeState) observe(found []string, whole bool, now time.Time) bool {
	changed := false
	if whole {
		kept := n.open[:0]
		for _, notice := range n.open {
			if slices.Contains(found, notice.Text) {
				kept = append(kept, notice)
			} else {
				changed = true
			}
		}
		n.open = kept
		for text := range n.dismissed {
			if !slices.Contains(found, text) {
				delete(n.dismissed, text)
			}
		}
	}
	for _, text := range found {
		if n.dismissed[text] || n.has(text) || len(n.open) >= maxNotices {
			continue
		}
		n.open = append(n.open, noticeView{Text: text, Since: now.UTC()})
		changed = true
	}
	return changed
}

func (n *noticeState) has(text string) bool {
	for _, notice := range n.open {
		if notice.Text == text {
			return true
		}
	}
	return false
}

// dismiss closes an open notice, or all on empty text, and says whether any was.
func (n *noticeState) dismiss(text string) bool {
	kept := n.open[:0]
	closed := false
	for _, notice := range n.open {
		if text == "" || notice.Text == text {
			if n.dismissed == nil {
				n.dismissed = map[string]bool{}
			}
			n.dismissed[notice.Text] = true
			closed = true
			continue
		}
		kept = append(kept, notice)
	}
	n.open = kept
	return closed
}

func (n *noticeState) view() []noticeView {
	if len(n.open) == 0 {
		return nil
	}
	return append([]noticeView(nil), n.open...)
}

// claudeModes maps the words claude's footer shows to its own permission mode names. A
// footer word not here passes through as shown, never guessed into a name.
var claudeModes = map[string]string{
	"bypass permissions": "bypassPermissions",
	"accept edits":       "acceptEdits",
	"plan mode":          "plan",
	"auto mode":          "auto",
	"manual mode":        "default",
}

// claudeModeFooter is the footer's mode segment, `⏵⏵ bypass permissions on` or
// `⏸ manual mode on`, read off 2.1.332 (testdata/claude-notices).
var claudeModeFooter = regexp.MustCompile(`^\s*(?:⏵⏵|⏸)\s+([a-z][a-z ]*?) on\b`)

// claudeModelBanner is the welcome box's model line, `Opus 5.5 with high effort · Claude
// Ultra`. claude redraws it on /model, but not on /effort, so its effort is not read.
var claudeModelBanner = regexp.MustCompile(`^▝▜█+▀\s+(.+?)(?: with \S+ effort)? · `)

// claudeEffortMark is the effort readout claude shows over the input box for a while
// after it starts or the effort moves, `◐ medium · /effort`.
var claudeEffortMark = regexp.MustCompile(`[●◐○◉◑◒◓]\s+([a-z]+) · /effort\s*$`)

// screenSettings is what claude's chrome shows of its settings now. Each field is ""
// when this screen does not show it.
func screenSettings(seat string, lines []string) harnessView {
	if reader, ok := capability[noticeReader](seat); ok {
		return reader.screenSettings(lines)
	}
	return harnessView{}
}

// claudeScreenSettings is screenSettings for claude's screen.
func claudeScreenSettings(lines []string) harnessView {
	var view harnessView
	for _, line := range lines {
		if match := claudeModelBanner.FindStringSubmatch(line); match != nil {
			view.Model = match[1]
		}
		if match := claudeEffortMark.FindStringSubmatch(line); match != nil {
			view.Effort = match[1]
		}
	}
	for index := len(lines) - 1; index >= 0; index-- {
		if strings.TrimSpace(lines[index]) == "" {
			continue
		}
		if match := claudeModeFooter.FindStringSubmatch(lines[index]); match != nil {
			view.Mode = match[1]
			if name, ok := claudeModes[match[1]]; ok {
				view.Mode = name
			}
		}
		break
	}
	return view
}

// settingsState is each source's latest reading. A screen reading sticks after its mark
// scrolls away, stamped when its value last moved, so a newer transcript line wins.
type settingsState struct {
	screenMode, screenModel, screenEffort reading
	file                                  fileSettings
}

// observe folds one screen into the sticky readings and says whether any moved.
func (s *settingsState) observe(seen harnessView, now time.Time) bool {
	changed := false
	for _, pair := range []struct {
		held *reading
		seen string
	}{{&s.screenMode, seen.Mode}, {&s.screenModel, seen.Model}, {&s.screenEffort, seen.Effort}} {
		if pair.seen != "" && pair.seen != pair.held.value {
			*pair.held = reading{pair.seen, now}
			changed = true
		}
	}
	return changed
}

// view is the newest reading per field. Mode is the screen's first, since claude writes a
// mode to its transcript only at start and resume, never on shift+tab.
func (s *settingsState) view() *harnessView {
	view := harnessView{
		Mode:   s.screenMode.value,
		Model:  newer(s.screenModel, s.file.model).value,
		Effort: newer(s.screenEffort, s.file.effort).value,
	}
	if view.Mode == "" {
		view.Mode = s.file.mode
	}
	if view.Model == "" {
		view.Model = s.file.requestModel
	}
	if view.Effort == "" {
		view.Effort = s.file.requestEffort
	}
	if view == (harnessView{}) {
		return nil
	}
	return &view
}

// fileSettings is what a claude transcript says of its settings. model and effort come
// from a /model or /effort the seat ran, and the request fields from its latest request.
type fileSettings struct {
	mode                        string
	model, effort               reading
	requestModel, requestEffort string
}

// claudeSettingsLine is the part of a claude transcript line that carries a setting. The
// format is claude's and unversioned, so a field not named here is never read.
type claudeSettingsLine struct {
	Type           string          `json:"type"`
	IsSidechain    bool            `json:"isSidechain"`
	Timestamp      string          `json:"timestamp"`
	PermissionMode string          `json:"permissionMode"`
	RequestedModel string          `json:"requestedModel"`
	Effort         string          `json:"effort"`
	Message        json.RawMessage `json:"message"`
}

var (
	// claudeSetModel is /model's answer, `Set model to `Sonnet 5.5` for this session only`.
	claudeSetModel = regexp.MustCompile("<local-command-stdout>Set model to `?([^`<]+?)`?(?: with \\S+ effort)?(?: for this session only)?(?: \\(|</local-command-stdout>)")
	// claudeSetEffort is /effort's answer, `Set effort level to low (saved as ...): ...`.
	claudeSetEffort = regexp.MustCompile(`<local-command-stdout>Set effort level to ([a-z]+)\b`)
)

// claudeSettingsOf reads a transcript's lines, oldest first, for its latest settings.
func claudeSettingsOf(lines [][]byte) fileSettings {
	var found fileSettings
	for _, raw := range lines {
		var line claudeSettingsLine
		if json.Unmarshal(raw, &line) != nil || line.IsSidechain {
			continue
		}
		switch line.Type {
		case "permission-mode":
			if line.PermissionMode != "" {
				found.mode = line.PermissionMode
			}
		case "assistant":
			if line.RequestedModel != "" {
				found.requestModel = line.RequestedModel
			}
			if line.Effort != "" {
				found.requestEffort = line.Effort
			}
		case "user":
			var message struct {
				Content any `json:"content"`
			}
			if json.Unmarshal(line.Message, &message) != nil {
				continue
			}
			text, ok := message.Content.(string)
			if !ok || !strings.Contains(text, "<local-command-stdout>Set ") {
				continue
			}
			at, _ := time.Parse(time.RFC3339Nano, line.Timestamp)
			if match := claudeSetModel.FindStringSubmatch(text); match != nil {
				found.model = reading{match[1], at.UTC()}
			}
			if match := claudeSetEffort.FindStringSubmatch(text); match != nil {
				found.effort = reading{match[1], at.UTC()}
			}
		}
	}
	return found
}

// observeScreen folds one screen into the seat's notices and settings, under s.mu, and
// says whether the view moved.
func (s *ptySession) observeScreen(lines []string, now time.Time) bool {
	text := strings.Join(lines, "\n")
	if !s.observed.set || s.observed.text != text {
		found, whole := harnessNotices(s.seat, lines)
		s.observed = observedMemo{text: text, found: found, whole: whole, view: screenSettings(s.seat, lines), set: true}
	}
	changed := s.notices.observe(s.observed.found, s.observed.whole, now)
	return s.settings.observe(s.observed.view, now) || changed
}

// observedMemo is what the harness readers found on one screen text.
type observedMemo struct {
	text  string
	found []string
	whole bool
	view  harnessView
	set   bool
}

// setFileSettings keeps a transcript's settings and says whether they moved.
func (s *ptySession) setFileSettings(next fileSettings) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings.file == next {
		return false
	}
	s.settings.file = next
	return true
}

// dismissNotice closes a seat's notice for Kai. An empty text closes every one.
func (d *daemon) dismissNotice(cl *client, message frame) error {
	if cl.web {
		if err := d.typingRefusal(cl, "a process inside a treehouse session cannot dismiss a notice as the operator"); err != nil {
			return err
		}
	}
	if message.Session == "" {
		return withExit(exitUsage, errors.New("dismiss_notice needs a session"))
	}
	s := d.session(message.Session)
	if s == nil {
		return withExit(exitUsage, fmt.Errorf("no live session named %s", message.Session))
	}
	s.mu.Lock()
	closed := s.notices.dismiss(message.Text)
	s.mu.Unlock()
	if closed {
		d.pushSessions()
	}
	return cl.c.write(frame{Type: "notice_dismissed", ID: message.ID, Session: message.Session})
}
