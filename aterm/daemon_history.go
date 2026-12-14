package main

// The history a late client is replayed: the output ring, and the PTY sizes it was drawn
// at, which the holder and the daemon both keep. See references/sizing.md.

import (
	"bytes"
	"unicode/utf8"
)

// sizeMark says the program drew for Rows by Cols from stream offset Offset on.
type sizeMark struct {
	Offset int64 `json:"offset"`
	Rows   int   `json:"rows"`
	Cols   int   `json:"cols"`
}

// sizeMarks are in stream order, and each differs in size from the one before.
type sizeMarks []sizeMark

// add records the size from offset on. A size nothing was drawn at is replaced.
func (m sizeMarks) add(offset int64, rows, cols int) sizeMarks {
	for len(m) > 0 && m[len(m)-1].Offset >= offset {
		offset, m = m[len(m)-1].Offset, m[:len(m)-1]
	}
	if len(m) > 0 && m[len(m)-1].Rows == rows && m[len(m)-1].Cols == cols {
		return m
	}
	return append(m, sizeMark{offset, rows, cols})
}

// trim drops the marks before start, keeping the size in effect there.
func (m sizeMarks) trim(start int64) sizeMarks {
	first := 0
	for first+1 < len(m) && m[first+1].Offset <= start {
		first++
	}
	return m[first:]
}

// sizedRun is a stretch of history drawn at one size, which is zero when none is known.
type sizedRun struct {
	rows, cols int
	data       []byte
	offset     int64
}

// split cuts history, which starts at stream offset offset, where the size changed.
func (m sizeMarks) split(history []byte, offset int64) []sizedRun {
	m = m.trim(offset)
	run := sizedRun{data: history, offset: offset}
	if len(m) == 0 {
		return []sizedRun{run}
	}
	run.rows, run.cols = m[0].Rows, m[0].Cols
	var runs []sizedRun
	for _, mark := range m[1:] {
		at := mark.Offset - run.offset
		if at >= int64(len(run.data)) {
			break
		}
		if at > 0 {
			before := run
			before.data = run.data[:at]
			runs = append(runs, before)
			run.data, run.offset = run.data[at:], mark.Offset
		}
		run.rows, run.cols = mark.Rows, mark.Cols
	}
	return append(runs, run)
}

// cutLookahead bounds how much more a cut gives up to start somewhere clean.
const cutLookahead = 64 << 10

// cutPoint is where a ring over its limit by over bytes is cut, so what is left starts
// no escape sequence or character halfway. An escape never sits inside either.
func cutPoint(ring []byte, over int) int {
	window := ring[over:min(len(ring), over+cutLookahead)]
	if at := bytes.IndexByte(window, 0x1b); at >= 0 {
		return over + at
	}
	if at := bytes.IndexByte(window, '\n'); at >= 0 {
		return over + at + 1
	}
	for over < len(ring) && !utf8.RuneStart(ring[over]) {
		over++
	}
	return over
}
