package main

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Reading a draft whole before it is cleared. A box that cannot be read whole is left
// alone, since clearing it would delete what the stash does not hold (COI-5489).

var (
	// foldedPaste is claude's mark for text it holds but does not draw.
	foldedPaste = regexp.MustCompile(`\[(?:Pasted text|\.\.\.Truncated text) #\d+(?: \+(\d+) lines)?(?:\.\.\.)?\]`)
	imageMark   = regexp.MustCompile(`\[Image #\d+\]`)
	pastedImage = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp)['"]?\s*$`)
)

const (
	gooseMark        = ">"
	goosePlaceholder = "> Enter to send · Ctrl+J newline"
)

var errBoxUnread = errors.New("its box cannot be read right now")

// claudeBoxRows is claude's box, one line each, without its mark and indent. Faint
// placeholder text is nobody's and is not drawn here.
func claudeBoxRows(scr *screen) (rows []string, ok bool) {
	top, bottom, found := claudeBox(scr.text())
	if !found {
		return nil, false
	}
	typed := scr.typedText()
	for index := top; index < bottom && index < len(typed); index++ {
		line := strings.TrimRight(typed[index], " ")
		if index == top {
			line = strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(line, promptMark), shellMark), "  ")
		} else {
			line = strings.TrimPrefix(line, "  ")
		}
		rows = append(rows, line)
	}
	return rows, true
}

// unfold puts each paste claude folded back in its place, the latest paste of that
// many lines for the latest mark.
func unfold(text string, pastes []string) (string, error) {
	left := slices.Clone(pastes)
	take := func(match func(string) bool) (string, bool) {
		for index := len(left) - 1; index >= 0; index-- {
			if match(left[index]) {
				found := left[index]
				left = slices.Delete(left, index, index+1)
				return found, true
			}
		}
		return "", false
	}
	for _, mark := range []*regexp.Regexp{foldedPaste, imageMark} {
		spans := mark.FindAllStringSubmatchIndex(text, -1)
		for i := len(spans) - 1; i >= 0; i-- {
			span := spans[i]
			want := 0
			if len(span) > 3 && span[2] >= 0 {
				want, _ = strconv.Atoi(text[span[2]:span[3]])
			}
			paste, found := take(func(p string) bool {
				if mark == imageMark {
					return pastedImage.MatchString(p)
				}
				return strings.Count(p, "\n") == want
			})
			if !found {
				return "", errors.New("its box folds away " + text[span[0]:span[1]] +
					", which this daemon did not see typed, so it cannot be stashed whole")
			}
			text = text[:span[0]] + paste + text[span[1]:]
		}
	}
	return text, nil
}

// claudeDraft picks what to stash from the box and the keys. The keys hold the real
// line breaks, and the box holds what a moved cursor or a word delete left.
func claudeDraft(rows []string, shell bool, typed string, pastes []string, screenRows int) (text, spare string, err error) {
	shown, err := unfold(strings.TrimSpace(strings.Join(rows, "\n")), pastes)
	if err != nil {
		return "", "", err
	}
	typed = strings.TrimSpace(typed)
	// A shell mode draft was typed with its own mark first.
	if shell {
		typed = strings.TrimSpace(strings.TrimPrefix(typed, shellMark))
	}
	text = shown
	switch {
	case typed != "" && squeeze(typed) == squeeze(shown):
		text = typed
	// A box this tall may have scrolled, so keys that hold all it shows hold more.
	case len(rows) >= screenRows/2 && strings.Contains(squeeze(typed), squeeze(shown)):
		text = typed
	case typed != "":
		spare = typed
	}
	if shell {
		text = shellMark + text
	}
	return text, spare, nil
}

// captureDraft is the whole of what the seat's box holds. Caller holds mu.
func (s *ptySession) captureDraft() (text, spare string, err error) {
	typed := string(s.keys.tail)
	if s.seat == "claude" {
		if s.scr == nil {
			return "", "", errBoxUnread
		}
		_, shell, ok := s.scr.claudeInput(s.countsWords())
		rows, drawn := claudeBoxRows(s.scr)
		if !ok || !drawn {
			return "", "", errBoxUnread
		}
		return claudeDraft(rows, shell, typed, s.life.pastes, s.scr.rows)
	}
	// The other harnesses' boxes are not read, so the keys are all there is.
	switch {
	case s.life.blind:
		return "", "", errors.New("this daemon took over with text maybe already in its box, so it cannot be stashed whole")
	case s.keys.lost && strings.ContainsAny(typed, popupMarks):
		return "", "", errors.New("its box may hold a completion no key typed, so it cannot be stashed whole")
	case s.keys.recalled || s.keys.kept:
		return "", "", errors.New("its box may hold a line no key typed, so it cannot be stashed whole")
	case strings.TrimSpace(typed) == "":
		return "", "", errors.New("this daemon has no record of what was typed there")
	}
	return strings.TrimSpace(typed), "", nil
}

// gooseBoxEmpty is goose's prompt mark alone on the cursor's row, or its placeholder.
func gooseBoxEmpty(s *screen) bool {
	all := s.text()
	if s.row >= len(all) {
		return false
	}
	row := strings.TrimSpace(all[s.row])
	return row == gooseMark || row == goosePlaceholder
}

// boxDrawnEmpty is whether the seat's box is drawn with nothing in it, and whether
// this harness's box can be told at all. Caller holds mu.
func (s *ptySession) boxDrawnEmpty() (empty, readable bool) {
	if s.scr == nil {
		return false, false
	}
	if s.seat == "claude" {
		text, _, ok := s.scr.claudeInput(false)
		return ok && (text == "" || s.isLeftover(text)), ok
	}
	if s.seat == "goose" {
		return gooseBoxEmpty(s.scr), true
	}
	if reader := emptyBox[s.seat]; reader != nil {
		return reader(s.scr), true
	}
	return false, false
}
