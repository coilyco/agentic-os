package main

import (
	"bytes"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

// screen is the text a terminal would show now, rebuilt from the program's output.
// A reader's approximation: moves and erases, no color or mouse. docs/aterm-daemon.md
type screen struct {
	rows, cols  int
	cells       [][]rune
	row, col    int
	savedR      int
	savedC      int
	main        [][]rune
	alternate   bool
	parser      *ansi.Parser
	wrapPending bool
	top, bottom int
	faint       bool
	colored     bool // the pen has a foreground colour
	// escaped and inString say where the last write left off, for maskStrings.
	escaped, inString bool
	// gen counts changes to the cells, and memo holds lines per gen: text, then typedText.
	gen   uint64
	memo  [2]linesMemo
	input inputMemo
}

// inputMemo is claudeInput's answer for one change of the cells and one value of keys.
type inputMemo struct {
	gen       uint64
	keys      bool
	text      string
	shell, ok bool
	set       bool
}

type linesMemo struct {
	gen   uint64
	lines []string
	set   bool
}

// blank marks a cell nothing was written to, and tail the right half of a wide rune.
// faintCell flags a dim cell (claude's placeholder), colorCell a foreground colour.
const (
	blank     = rune(0)
	tail      = rune(-1)
	faintCell = rune(1 << 24)
	colorCell = rune(1 << 25)
)

func newScreen(rows, cols int) *screen {
	s := &screen{}
	s.cells = makeCells(max(rows, 1), max(cols, 1))
	s.rows, s.cols = len(s.cells), len(s.cells[0])
	s.bottom = s.rows - 1
	s.parser = ansi.NewParser()
	s.parser.SetHandler(ansi.Handler{
		Print:     s.print,
		Execute:   s.execute,
		HandleCsi: s.csi,
		HandleEsc: s.esc,
	})
	return s
}

func makeCells(rows, cols int) [][]rune {
	cells := make([][]rune, rows)
	for index := range cells {
		cells[index] = make([]rune, cols)
	}
	return cells
}

// fitCells keeps what fits of old from the top left corner.
func fitCells(old [][]rune, rows, cols int) [][]rune {
	next := makeCells(rows, cols)
	for index := 0; index < min(rows, len(old)); index++ {
		copy(next[index], old[index])
	}
	return next
}

// write feeds terminal output into the screen.
func (s *screen) write(data []byte) {
	s.gen++
	s.parser.Parse(s.maskStrings(data))
}

// maskStrings hides non-ASCII bytes in control strings, on a copy, since the parser
// ends one at 0x9C, which "✳" holds. See references/screen-model.md.
func (s *screen) maskStrings(data []byte) []byte {
	out, copied := data, false
	for index, b := range data {
		switch {
		case s.inString:
			switch {
			case b == 0x07 || b == 0x18 || b == 0x1a:
				s.inString = false
			case b == 0x1b:
				s.inString, s.escaped = false, true
			case b >= 0x80:
				if !copied {
					out, copied = bytes.Clone(data), true
				}
				out[index] = '?'
			}
		case s.escaped:
			s.escaped = b == 0x1b
			// OSC, DCS, SOS, PM and APC.
			s.inString = b == ']' || b == 'P' || b == 'X' || b == '^' || b == '_'
		default:
			s.escaped = b == 0x1b
		}
	}
	return out
}

// resize keeps what fits of the old contents from the top left corner.
func (s *screen) resize(rows, cols int) {
	rows, cols = max(rows, 1), max(cols, 1)
	if rows == s.rows && cols == s.cols {
		return
	}
	s.gen++
	s.cells, s.rows, s.cols = fitCells(s.cells, rows, cols), rows, cols
	s.top, s.bottom = 0, rows-1
	s.row, s.col = min(s.row, rows-1), min(s.col, cols-1)
}

func (s *screen) print(r rune) {
	width := max(runewidth.RuneWidth(r), 1)
	if s.wrapPending || s.col+width > s.cols {
		s.col = 0
		s.lineFeed()
	}
	s.wrapPending = false
	if s.faint {
		r |= faintCell
	}
	if s.colored {
		r |= colorCell
	}
	s.cells[s.row][s.col] = r
	if width == 2 && s.col+1 < s.cols {
		s.cells[s.row][s.col+1] = tail
	}
	s.col += width
	if s.col >= s.cols {
		s.col = s.cols - 1
		s.wrapPending = true
	}
}

func (s *screen) execute(b byte) {
	switch b {
	case '\r':
		s.col, s.wrapPending = 0, false
	case '\n', '\v', '\f':
		s.lineFeed()
	case '\b':
		s.col, s.wrapPending = max(s.col-1, 0), false
	case '\t':
		s.col, s.wrapPending = min((s.col/8+1)*8, s.cols-1), false
	}
}

func (s *screen) lineFeed() {
	switch {
	case s.row == s.bottom:
		s.scrollUp(s.top, s.bottom, 1)
	case s.row < s.rows-1:
		s.row++
	}
}

// scrollUp deletes n lines at top within the region and blanks the bottom ones.
func (s *screen) scrollUp(top, bottom, n int) {
	n = min(n, bottom-top+1)
	copy(s.cells[top:], s.cells[top+n:bottom+1])
	for index := bottom - n + 1; index <= bottom; index++ {
		s.cells[index] = make([]rune, s.cols)
	}
}

// scrollDown inserts n blank lines at top within the region, pushing the rest down.
func (s *screen) scrollDown(top, bottom, n int) {
	n = min(n, bottom-top+1)
	copy(s.cells[top+n:bottom+1], s.cells[top:bottom+1-n])
	for index := top; index < top+n; index++ {
		s.cells[index] = make([]rune, s.cols)
	}
}

func (s *screen) esc(cmd ansi.Cmd) {
	switch cmd.Final() {
	case '7':
		s.savedR, s.savedC = s.row, s.col
	case '8':
		s.row, s.col = min(s.savedR, s.rows-1), min(s.savedC, s.cols-1)
	case 'M':
		if s.row > 0 {
			s.row--
		}
	case 'c':
		s.clear(0, s.rows)
		s.row, s.col, s.faint, s.colored = 0, 0, false, false
	}
}

// csi handles the sequences a TUI repaints with: moves, erases, line and cell
// inserts and deletes, scrolls, faint text, and the alternate screen.
func (s *screen) csi(cmd ansi.Cmd, params ansi.Params) {
	s.wrapPending = false
	arg := func(index, fallback int) int {
		value, _, _ := params.Param(index, fallback)
		return value
	}
	n := max(arg(0, 1), 1)
	switch int(cmd.Prefix())<<8 | int(cmd.Final()) {
	case 'A':
		s.row = max(s.row-n, 0)
	case 'B', 'e':
		s.row = min(s.row+n, s.rows-1)
	case 'C', 'a':
		s.col = min(s.col+n, s.cols-1)
	case 'D':
		s.col = max(s.col-n, 0)
	case 'E':
		s.row, s.col = min(s.row+n, s.rows-1), 0
	case 'F':
		s.row, s.col = max(s.row-n, 0), 0
	case 'G', '`':
		s.col = min(n-1, s.cols-1)
	case 'd':
		s.row = min(n-1, s.rows-1)
	case 'H', 'f':
		s.row, s.col = min(max(arg(0, 1), 1)-1, s.rows-1), min(max(arg(1, 1), 1)-1, s.cols-1)
	case 'J':
		s.eraseDisplay(arg(0, 0))
	case 'K':
		s.eraseLine(arg(0, 0))
	case 'L':
		if s.row >= s.top && s.row <= s.bottom {
			s.scrollDown(s.row, s.bottom, n)
		}
	case 'M':
		if s.row >= s.top && s.row <= s.bottom {
			s.scrollUp(s.row, s.bottom, n)
		}
	case 'r':
		s.setRegion(arg(0, 1)-1, arg(1, s.rows)-1)
	case 'P':
		s.deleteCells(n)
	case '@':
		s.insertCells(n)
	case 'X':
		s.eraseCells(s.col, s.col+n)
	case 'S':
		s.scrollUp(s.top, s.bottom, n)
	case 'T':
		s.scrollDown(s.top, s.bottom, n)
	case 's':
		s.savedR, s.savedC = s.row, s.col
	case 'u':
		s.row, s.col = min(s.savedR, s.rows-1), min(s.savedC, s.cols-1)
	case 'm':
		s.attributes(params)
	case '?'<<8 | 'h', '?'<<8 | 'l':
		s.privateMode(cmd, params)
	}
}

// attributes follows faint, the one text attribute that changes what a box holds.
func (s *screen) attributes(params ansi.Params) {
	if len(params) == 0 {
		s.faint, s.colored = false, false
	}
	for index := 0; index < len(params); index++ {
		code, more, _ := params.Param(index, 0)
		switch code {
		case 0:
			s.faint, s.colored = false, false
		case 22:
			s.faint = false
		case 2:
			s.faint = true
		case 39:
			s.colored = false
		case 30, 31, 32, 33, 34, 35, 36, 37, 90, 91, 92, 93, 94, 95, 96, 97:
			s.colored = true
		case 38, 48, 58:
			// 48 and 58 colour the background and underline, not the text.
			s.colored = s.colored || code == 38
			// A colour's own arguments, 5;n or 2;r;g;b or colon-joined, are not attributes.
			if more {
				for ; more && index+1 < len(params); _, more, _ = params.Param(index, 0) {
					index++
				}
				continue
			}
			switch kind, _, _ := params.Param(index+1, 0); kind {
			case 5:
				index += 2
			case 2:
				index += 4
			}
		}
	}
}

// privateMode switches the alternate screen, the only mode that changes what
// "the screen" means.
func (s *screen) privateMode(cmd ansi.Cmd, params ansi.Params) {
	on := cmd.Final() == 'h'
	for index := range params {
		mode, _, _ := params.Param(index, 0)
		if mode != 47 && mode != 1047 && mode != 1049 {
			continue
		}
		if on && !s.alternate {
			s.main, s.alternate = s.cells, true
			s.cells = makeCells(s.rows, s.cols)
			s.top, s.bottom = 0, s.rows-1
		} else if !on && s.alternate {
			// The main buffer was saved at the size before any resize on the alternate one.
			s.cells, s.alternate = fitCells(s.main, s.rows, s.cols), false
			s.top, s.bottom = 0, s.rows-1
			s.row, s.col = min(s.row, s.rows-1), min(s.col, s.cols-1)
		}
	}
}

func (s *screen) clear(from, to int) {
	for index := max(from, 0); index < min(to, s.rows); index++ {
		clear(s.cells[index])
	}
}

func (s *screen) eraseDisplay(mode int) {
	switch mode {
	case 0:
		s.eraseCells(s.col, s.cols)
		s.clear(s.row+1, s.rows)
	case 1:
		s.clear(0, s.row)
		s.eraseCells(0, s.col+1)
	default:
		s.clear(0, s.rows)
	}
}

func (s *screen) eraseLine(mode int) {
	switch mode {
	case 0:
		s.eraseCells(s.col, s.cols)
	case 1:
		s.eraseCells(0, s.col+1)
	default:
		s.eraseCells(0, s.cols)
	}
}

func (s *screen) eraseCells(from, to int) {
	for index := max(from, 0); index < min(to, s.cols); index++ {
		s.cells[s.row][index] = blank
	}
}

// setRegion sets the scroll margins, or resets them when they make no region,
// and homes the cursor as the terminal does.
func (s *screen) setRegion(top, bottom int) {
	s.top, s.bottom = 0, s.rows-1
	if top >= 0 && bottom < s.rows && top < bottom {
		s.top, s.bottom = top, bottom
	}
	s.row, s.col = 0, 0
}

func (s *screen) deleteCells(n int) {
	n = min(n, s.cols-s.col)
	line := s.cells[s.row]
	copy(line[s.col:], line[s.col+n:])
	clear(line[s.cols-n:])
}

func (s *screen) insertCells(n int) {
	n = min(n, s.cols-s.col)
	line := s.cells[s.row]
	copy(line[s.col+n:], line[s.col:s.cols-n])
	clear(line[s.col : s.col+n])
}

// cell is the rune drawn at a position, a space where nothing is, or off the screen.
func (s *screen) cell(row, col int) rune {
	if row < 0 || row >= s.rows || col < 0 || col >= s.cols {
		return ' '
	}
	if r := s.cells[row][col]; r != blank && r != tail {
		return r &^ (faintCell | colorCell)
	}
	return ' '
}

// span is the trimmed text of a row from one column to another, both included.
func (s *screen) span(row, from, to int) string {
	var text strings.Builder
	for col := from; col <= to; col++ {
		text.WriteRune(s.cell(row, col))
	}
	return strings.TrimSpace(text.String())
}

// text is the screen as lines, trailing blanks trimmed and trailing empty
// lines dropped.
func (s *screen) text() []string { return s.lines(true) }

// typedText is text with faint cells blank, so a placeholder does not read as typed.
func (s *screen) typedText() []string { return s.lines(false) }

// lines is rebuilt only after the cells change, since a seat reads it several times a
// tick (COI-5888). Each caller gets its own slice of the cached strings.
func (s *screen) lines(withFaint bool) []string {
	memo := &s.memo[0]
	if !withFaint {
		memo = &s.memo[1]
	}
	if !memo.set || memo.gen != s.gen {
		memo.gen, memo.lines, memo.set = s.gen, s.build(withFaint), true
	}
	return slices.Clone(memo.lines)
}

func (s *screen) build(withFaint bool) []string {
	lines := make([]string, 0, s.rows)
	for _, row := range s.cells {
		var line strings.Builder
		for _, r := range row {
			if r == tail {
				continue
			}
			if r&faintCell != 0 && !withFaint {
				r = blank
			}
			r &^= faintCell | colorCell
			if r == blank {
				r = ' '
			}
			line.WriteRune(r)
		}
		lines = append(lines, strings.TrimRight(line.String(), " "))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
