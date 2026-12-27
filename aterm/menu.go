package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A port of aterm-client/src/lib/choices.ts (COI-5892), held to it by menu-goldens.json.
// Columns count runes, where the client counts UTF-16 units.

type menuOption struct {
	Label       string  `json:"label"`
	Description string  `json:"description"`
	FreeText    bool    `json:"free_text"`
	Checked     *bool   `json:"checked,omitempty"`
	Number      *int    `json:"number,omitempty"`
	Preview     *string `json:"preview,omitempty"`
}

type menu struct {
	Header      string       `json:"header"`
	Question    string       `json:"question"`
	Options     []menuOption `json:"options"`
	Cursor      int          `json:"cursor"`
	Cancellable bool         `json:"cancellable"`
	Multi       bool         `json:"multi"`
	// Hidden counts options scrolled off the top of a screen too short for the dialog.
	Hidden int `json:"hidden,omitempty"`
	// Waiting is a screen that asks nothing and waits on Enter.
	Waiting bool `json:"waiting,omitempty"`
	// Notes is a dialog that takes a note on `n`.
	Notes bool `json:"notes,omitempty"`
}

// jsSpace is JavaScript's \s, which RE2's is narrower than.
const jsSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var (
	menuFooter     = regexp.MustCompile(`(?i)\b(Enter|Esc) to\b`)
	menuRule       = regexp.MustCompile(`^[` + jsSpace + `│|]*[─━╭╰┌└]{3,}`)
	menuChip       = regexp.MustCompile(`^[☐☒✔✓■□][` + jsSpace + `]+`)
	menuTabBar     = regexp.MustCompile(`^←[` + jsSpace + `]+[☐☒✔✓■□][` + jsSpace + `]`)
	menuAskTitle   = regexp.MustCompile(`^Ask[` + jsSpace + `]+·[` + jsSpace + `]+`)
	menuAskTabs    = regexp.MustCompile(`^Ask[` + jsSpace + `]{2,}.*[` + jsSpace + `]Submit$`)
	menuQuoteBar   = regexp.MustCompile(`^│[` + jsSpace + `]?`)
	menuScrollMark = regexp.MustCompile(`^[↑↓][` + jsSpace + `]`)
	menuFreeText   = regexp.MustCompile(`(?i)^type something( else)?\.?$`)
	menuCheckbox   = regexp.MustCompile(`^\[([ ✔✓xX])\][` + jsSpace + `]+`)
	menuActionRow  = regexp.MustCompile(`(?i)^(next|submit)$`)
	menuNumbered   = regexp.MustCompile(`^[` + jsSpace + `]*\d+\.[` + jsSpace + `]`)
	menuItemStart  = regexp.MustCompile(`^\d+\.[` + jsSpace + `]`)
	menuLead       = regexp.MustCompile(`^\d+\.[` + jsSpace + `]+`)
	menuPrinted    = regexp.MustCompile(`^(\d+)\.`)
	menuContinue   = regexp.MustCompile(`(?i)^(?:login successful\.[` + jsSpace + `]+)?press enter to continue(?:…|\.{3})?$`)
	menuLogo       = regexp.MustCompile(`[█▓░▄]|^\.{5,}`)
	menuBoxTop     = regexp.MustCompile(`┌─+┐[` + jsSpace + `]*$`)
	menuBoxSide    = regexp.MustCompile(`│[` + jsSpace + `]*$`)
	menuNotes      = regexp.MustCompile(`(?i)\bn to add notes\b`)
	menuSubmitRow  = regexp.MustCompile(`(?i)^submit answers$`)
	menuEscTo      = regexp.MustCompile(`(?i)Esc to`)
	menuEnterSel   = regexp.MustCompile(`(?i)\bEnter to select\b`)
	menuHard       = regexp.MustCompile(`^[●→][` + jsSpace + `]|^[^:]{1,30}:[` + jsSpace + `]{2}`)
	menuSpaces     = regexp.MustCompile(`[` + jsSpace + `]+`)
	menuNonSpace   = regexp.MustCompile(`[^` + jsSpace + `]`)
	menuDigits     = regexp.MustCompile(`\d+`)
)

const (
	menuCursor        = "❯"
	menuQuestionLines = 8
	menuContinueLines = 24
)

// trimJS is String.prototype.trim and friends.
func trimJS(s string) string      { return strings.TrimFunc(s, unicode.IsSpace) }
func trimStartJS(s string) string { return strings.TrimLeftFunc(s, unicode.IsSpace) }
func trimEndJS(s string) string   { return strings.TrimRightFunc(s, unicode.IsSpace) }

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// runeSlice is s.slice(from, to) counted in runes.
func runeSlice(s string, from, to int) string {
	runes := []rune(s)
	from, to = max(0, min(from, len(runes))), max(0, min(to, len(runes)))
	if from >= to {
		return ""
	}
	return string(runes[from:to])
}

func menuRuneIndex(s, sub string) int {
	at := strings.Index(s, sub)
	if at < 0 {
		return -1
	}
	return runeLen(s[:at])
}

// searchRune is s.search(re), the rune index of the first match or -1.
func searchRune(re *regexp.Regexp, s string) int {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return -1
	}
	return runeLen(s[:loc[0]])
}

func runeAt(s string, at int) string {
	if at < 0 {
		return ""
	}
	for index, r := range []rune(s) {
		if index == at {
			return string(r)
		}
	}
	return ""
}

// rowAt is lines[at] ?? "".
func rowAt(lines []string, at int) string {
	if at < 0 || at >= len(lines) {
		return ""
	}
	return lines[at]
}

// detectMenu is the last select menu on screen, or nil when none is showing.
func detectMenu(lines []string) *menu {
	// The client's strip(line) never changed a line, so the port reads them as drawn.
	if waiting := detectContinue(lines); waiting != nil {
		return waiting
	}
	pane := previewPane(lines)
	if pane != nil {
		lines = pane.lines
	}
	cursorRow := lastIndex(lines, func(_ int, line string) bool { return strings.HasPrefix(trimStartJS(line), menuCursor) })
	column := -1
	if cursorRow != -1 {
		column = menuRuneIndex(lines[cursorRow], menuCursor)
	}
	lost := cursorRow == -1
	if lost {
		row, col, ok := optionsWithoutCursor(lines)
		if !ok {
			return nil
		}
		cursorRow, column = row, col
	}
	optionAt := func(line string) (string, bool) {
		lead, rest := runeSlice(line, 0, column+2), runeSlice(line, column+2, runeLen(line))
		if trimJS(lead) != "" && trimJS(lead) != menuCursor {
			return "", false
		}
		if trimJS(rest) != "" && !strings.HasPrefix(rest, " ") {
			return trimJS(rest), true
		}
		if menuActionRow.MatchString(trimJS(rest)) {
			return trimJS(rest), true
		}
		return "", false
	}
	isOption := func(line string) bool { _, ok := optionAt(line); return ok }
	top := cursorRow
	rowAbove := func(at int) int {
		if menuRule.MatchString(rowAt(lines, at-1)) && isOption(rowAt(lines, at-2)) {
			return at - 1
		}
		return at
	}
	for above := rowAbove(top); above > 0 && (isOption(lines[above-1]) || isDescription(lines[above-1], column)); above = rowAbove(top) {
		top = above - 1
	}
	for top < cursorRow && !isOption(lines[top]) {
		top++
	}
	options := []menuOption{}
	cursor := -1
	row := top
scan:
	for ; row < len(lines); row++ {
		line := lines[row]
		label, ok := optionAt(line)
		switch {
		case ok:
			if strings.HasPrefix(trimStartJS(line), menuCursor) {
				cursor = len(options)
			}
			numbered := menuLead.ReplaceAllString(label, "")
			box := menuCheckbox.FindStringSubmatch(numbered)
			text := numbered
			if box != nil {
				text = numbered[len(box[0]):]
			}
			option := menuOption{Label: text, FreeText: menuFreeText.MatchString(text)}
			if box != nil {
				checked := box[1] != " "
				option.Checked = &checked
			}
			if printed := menuPrinted.FindStringSubmatch(label); printed != nil {
				number := atoiDigits(printed[1])
				option.Number = &number
			}
			if pane != nil && pane.origin[row] == pane.shown {
				shown := pane.text
				option.Preview = &shown
			}
			options = append(options, option)
		case menuRule.MatchString(line) && isOption(rowAt(lines, row+1)):
			continue
		case len(options) > 0 && isDescription(line, column):
			last := &options[len(options)-1]
			if pane != nil {
				last.Label = last.Label + " " + trimJS(line)
			} else {
				last.Description = trimJS(last.Description + " " + trimJS(line))
			}
		default:
			break scan
		}
	}
	footerRows := lines[min(row, len(lines)):min(row+5, len(lines))]
	footerAt := slices.IndexFunc(footerRows, menuFooter.MatchString)
	footerText := ""
	if footerAt >= 0 {
		footerText = strings.Join(footerRows[footerAt:], " ")
	}
	reviewing := slices.ContainsFunc(options, func(option menuOption) bool { return menuSubmitRow.MatchString(option.Label) })
	if (footerAt < 0 && !reviewing) || len(options) < 2 || (cursor == -1 && !lost) {
		return nil
	}
	firstNumber := 1
	for _, option := range options {
		if option.Number != nil {
			firstNumber = *option.Number
			break
		}
	}
	windowed := false
	for _, line := range lines[max(0, top-2):max(0, top)] {
		windowed = windowed || menuScrollMark.MatchString(trimJS(line))
	}
	hidden := 0
	if !windowed {
		hidden = max(0, firstNumber-1)
	}
	multi := slices.ContainsFunc(options, func(option menuOption) bool { return option.Checked != nil })
	cancellable := menuEscTo.MatchString(footerText)
	if hidden > 0 {
		return &menu{Options: options, Cursor: cursor, Cancellable: cancellable, Multi: multi, Hidden: hidden}
	}
	paragraphs := strings.Split(questionAbove(lines, top), "\n\n")
	first, rest := paragraphs[0], paragraphs[1:]
	tabbed := menuTabBar.MatchString(first) || menuAskTabs.MatchString(first)
	var titled *regexp.Regexp
	for _, mark := range []*regexp.Regexp{menuChip, menuAskTitle} {
		if mark.MatchString(first) {
			titled = mark
			break
		}
	}
	header := ""
	if titled != nil {
		header = titled.ReplaceAllString(first, "")
	}
	body := append([]string{first}, rest...)
	if titled != nil || tabbed {
		body = rest
	}
	return &menu{Header: header, Question: trimJS(strings.Join(body, "\n\n")), Options: options, Cursor: cursor, Cancellable: cancellable, Multi: multi, Notes: pane != nil && pane.notes}
}

func atoiDigits(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// lastIndex is findLastIndex.
func lastIndex(lines []string, match func(at int, line string) bool) int {
	for at := len(lines) - 1; at >= 0; at-- {
		if match(at, lines[at]) {
			return at
		}
	}
	return -1
}

func isDescription(line string, column int) bool {
	indent := runeLen(line) - runeLen(trimStartJS(line))
	return trimJS(line) != "" && indent > column+2
}

// optionsWithoutCursor anchors a dialog that lost its highlight on its last numbered row.
func optionsWithoutCursor(lines []string) (row, column int, ok bool) {
	footer := lastIndex(lines, func(_ int, line string) bool { return menuEnterSel.MatchString(line) })
	if footer == -1 || !strings.Contains(strings.Join(lines[footer:min(footer+4, len(lines))], " "), "to navigate") {
		return 0, 0, false
	}
	row = lastIndex(lines, func(at int, line string) bool { return at < footer && menuNumbered.MatchString(line) })
	if row == -1 {
		return 0, 0, false
	}
	return row, max(0, runeLen(lines[row])-runeLen(trimStartJS(lines[row]))-2), true
}

// questionAbove is the paragraphs between the nearest rule and the options.
func questionAbove(lines []string, top int) string {
	var found []string
	taken := 0
	for row := top - 1; row >= 0 && taken < menuQuestionLines; row-- {
		if menuRule.MatchString(lines[row]) {
			break
		}
		drawn := trimJS(lines[row])
		line := menuQuoteBar.ReplaceAllString(drawn, "")
		if menuScrollMark.MatchString(line) {
			continue
		}
		if line == "" {
			if len(found) > 0 && found[0] != "" {
				found = append([]string{""}, found...)
			}
			continue
		}
		found = append([]string{line}, found...)
		if line == drawn {
			taken++
		}
	}
	for len(found) > 0 && found[0] == "" {
		found = found[1:]
	}
	text := ""
	for _, line := range found {
		switch {
		case line == "":
			text += "\n"
		case strings.HasSuffix(text, "\n") || text == "":
			text += line
		case menuHard.MatchString(line):
			text += "\x00" + line
		default:
			text += " " + line
		}
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\n", "\n\n"), "\x00", "\n")
	return trimJS(text)
}

// detectContinue is a screen that waits on Enter alone, as a menu of one row.
func detectContinue(lines []string) *menu {
	last := lastIndex(lines, func(_ int, line string) bool { return trimJS(line) != "" })
	if last == -1 || !menuContinue.MatchString(trimJS(lines[last])) {
		return nil
	}
	var rows []string
	for row := last - 1; row >= 0 && len(rows) < menuContinueLines; row-- {
		if menuRule.MatchString(lines[row]) || menuLogo.MatchString(lines[row]) {
			break
		}
		rows = append([]string{trimJS(lines[row])}, rows...)
	}
	tail := ""
	if strings.HasPrefix(strings.ToLower(trimJS(lines[last])), "login successful") {
		tail = "Login successful."
	}
	joined := ""
	for _, line := range append(rows, tail) {
		if line == "" {
			if !strings.HasSuffix(joined, "\n") {
				joined += "\n"
			}
			continue
		}
		opens := menuItemStart.MatchString(line) || joined == "" || strings.HasSuffix(joined, "\n") || strings.HasSuffix(joined, ":")
		switch {
		case !opens:
			joined += " " + line
		case joined == "" || strings.HasSuffix(joined, "\n"):
			joined += line
		default:
			joined += "\n" + line
		}
	}
	return &menu{Question: trimJS(joined), Options: []menuOption{{Label: "Continue"}}, Waiting: true}
}

// menuPane is a question's preview box, drawn beside the options on their rows.
type menuPane struct {
	// lines is the screen with the box and the notes line taken out.
	lines []string
	// origin is, for each of those rows, its row on the screen.
	origin []int
	// shown is the screen row of the option the box shows, or -1.
	shown int
	text  string
	notes bool
}

func previewPane(lines []string) *menuPane {
	top := lastIndex(lines, func(_ int, line string) bool {
		at := searchRune(menuBoxTop, line)
		return at > 0 && trimJS(runeSlice(line, 0, at)) != ""
	})
	if top == -1 {
		return nil
	}
	column := searchRune(menuBoxTop, lines[top])
	bottom := -1
	for at := top + 1; at < len(lines); at++ {
		if runeAt(lines[at], column) == "└" {
			bottom = at
			break
		}
	}
	if bottom == -1 {
		return nil
	}
	inside := make([]string, 0, bottom-top)
	for _, line := range lines[top+1 : bottom] {
		cut := menuBoxSide.ReplaceAllString(runeSlice(line, column+1, runeLen(line)), "")
		inside = append(inside, trimEndJS(strings.TrimPrefix(cut, " ")))
	}
	after := bottom + 1
	for after < len(lines) && (trimJS(lines[after]) == "" || searchRune(menuNonSpace, lines[after]) >= column) {
		after++
	}
	pane := &menuPane{shown: -1}
	for at, line := range lines {
		kept := line
		if at >= top && at < after {
			kept = trimEndJS(runeSlice(line, 0, column))
			if trimJS(kept) == "" {
				continue
			}
		}
		pane.lines = append(pane.lines, kept)
		pane.origin = append(pane.origin, at)
	}
	for at := top; at < bottom; at++ {
		if strings.HasPrefix(trimStartJS(lines[at]), menuCursor) {
			pane.shown = at
			break
		}
	}
	tail := menuSpaces.ReplaceAllString(strings.Join(lines[bottom:], " "), " ")
	pane.notes = menuNotes.MatchString(tail)
	pane.text = strings.TrimRight(strings.Join(inside, "\n"), "\n")
	return pane
}
