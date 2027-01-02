package main

import (
	"bytes"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// programStatusFeature tells a client a session view may carry `reported`, the status
// the seat's program sent over OSC 7501 (COI-6290). See references/seat-state.md.
const programStatusFeature = "program-status"

// The states OSC 7501 v0.4 names. clear is a removal and never a state a record holds.
const (
	reportIdle    = "idle"
	reportWorking = "working"
	reportDone    = "done"
	reportBlocked = "blocked"
	reportError   = "error"
	reportClear   = "clear"
)

// The caps the spec sets on one report and on what a terminal keeps, so a program that
// writes as fast as it can never grows the daemon.
const (
	maxStatusSeq    = 4096
	maxStatusRecs   = 256
	maxStatusMsgEnc = 2732
	maxStatusMsgDec = 2048
	maxStatusTitEnc = 256
	maxStatusTitDec = 192
	maxStatusKey    = 16
	maxStatusID     = 128
	maxStatusDepth  = 8
	maxStatusSeg    = 32
)

// reportedStale bounds a working record by the output clock. The spec has no heartbeat,
// and a working harness repaints, so a minute of silence means the record is stale.
const reportedStale = time.Minute

// statusReply answers `OSC 7501 ; ?`. A program that gets none sends no report.
var statusReply = []byte("\x1b]7501;?:states=idle,working,done,blocked,error:" +
	"kinds=permission,question,auth\x1b\\")

var statusOpen = []byte("\x1b]7501;")

// statusRecord is what the last report for one id left behind.
type statusRecord struct {
	state, kind, app, title, msg string
	progress                     int
	at                           time.Time
}

// programStatus is a seat's picture of what its program says it is doing. Caller holds
// the session's mu. Records live in memory and an adopted holder's replay rebuilds them.
type programStatus struct {
	records map[string]*statusRecord
	// pending is a partly read sequence, or the start of an opener, across chunks.
	pending []byte
}

// reportedView is the root record as a client sees it. Progress is absent when the
// program gave none. Msg and Title are untrusted text a program wrote.
type reportedView struct {
	State    string    `json:"state"`
	Kind     string    `json:"kind,omitempty"`
	App      string    `json:"app,omitempty"`
	Title    string    `json:"title,omitempty"`
	Msg      string    `json:"msg,omitempty"`
	Progress *int      `json:"progress,omitempty"`
	At       time.Time `json:"at"`
}

// scan reads the reports in a chunk of the seat's output and says whether it held a
// probe. A report split across chunks is held until it ends.
func (p *programStatus) scan(chunk []byte, now time.Time) (probe bool) {
	data := chunk
	if len(p.pending) > 0 {
		data, p.pending = append(p.pending, chunk...), nil
	}
	for {
		start := bytes.Index(data, statusOpen)
		if start < 0 {
			p.pending = openerTail(data)
			return probe
		}
		rest := data[start+len(statusOpen):]
		end, width := statusEnd(rest)
		switch {
		case end == endBroken:
			// An ESC that is not a terminator ended the report. Read on from it.
			data = rest[bytes.IndexByte(rest, 0x1b):]
		case end == endOpen:
			if len(statusOpen)+len(rest) > maxStatusSeq {
				data = rest
				continue
			}
			p.pending = bytes.Clone(data[start:])
			return probe
		default:
			if len(statusOpen)+end+width <= maxStatusSeq {
				if string(rest[:end]) == "?" {
					probe = true
				} else {
					p.apply(string(rest[:end]), now)
				}
			}
			data = rest[end+width:]
		}
	}
}

const (
	endOpen   = -1
	endBroken = -2
)

// statusEnd is where a report's body ends and how many bytes its terminator takes.
func statusEnd(rest []byte) (end, width int) {
	for index, b := range rest {
		switch b {
		case 0x07:
			return index, 1
		case 0x1b:
			if index+1 >= len(rest) {
				return endOpen, 0
			}
			if rest[index+1] == '\\' {
				return index, 2
			}
			return endBroken, 0
		}
	}
	return endOpen, 0
}

// openerTail is the end of data that could be the start of an opener.
func openerTail(data []byte) []byte {
	for size := min(len(data), len(statusOpen)-1); size > 0; size-- {
		if bytes.HasPrefix(statusOpen, data[len(data)-size:]) {
			return bytes.Clone(data[len(data)-size:])
		}
	}
	return nil
}

// apply reads one report. Every pair is checked before a stored record is touched, so a
// report that breaks a rule changes nothing.
func (p *programStatus) apply(body string, now time.Time) {
	pairs := map[string]string{}
	for _, part := range strings.Split(body, ":") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if found && validStatusKey(key) && validStatusValue(value) {
			pairs[key] = value
		}
	}
	state := pairs["state"]
	switch state {
	case reportIdle, reportWorking, reportDone, reportBlocked, reportError, reportClear:
	default:
		return
	}
	id, hasID := pairs["id"]
	if hasID && !validStatusID(id) {
		return
	}
	if state == reportClear {
		p.clear(id)
		return
	}
	rec := &statusRecord{state: state, progress: -1, at: now}
	var ok bool
	if rec.title, ok = decodeStatusText(pairs["title"], maxStatusTitEnc, maxStatusTitDec); !ok {
		return
	}
	if rec.msg, ok = decodeStatusText(pairs["msg"], maxStatusMsgEnc, maxStatusMsgDec); !ok {
		return
	}
	if state == reportBlocked && slices.Contains([]string{"permission", "question", "auth"}, pairs["kind"]) {
		rec.kind = pairs["kind"]
	}
	if state == reportWorking || state == reportBlocked {
		if number, ok := statusProgress(pairs["progress"]); ok {
			rec.progress = number
		}
	}
	if validStatusApp(pairs["app"]) {
		rec.app = pairs["app"]
	}
	p.store(id, rec)
}

// store keeps a record under its id, dropping the least recently updated at the cap.
func (p *programStatus) store(id string, rec *statusRecord) {
	if p.records == nil {
		p.records = map[string]*statusRecord{}
	}
	if _, known := p.records[id]; !known && len(p.records) >= maxStatusRecs {
		oldest := ""
		for key, one := range p.records {
			if oldest == "" || one.at.Before(p.records[oldest].at) {
				oldest = key
			}
		}
		delete(p.records, oldest)
	}
	p.records[id] = rec
}

// clear removes the addressed record and every record beneath it, or all of them.
func (p *programStatus) clear(id string) {
	if id == "" {
		p.records = nil
		return
	}
	for key := range p.records {
		if key == id || strings.HasPrefix(key, id+"/") {
			delete(p.records, key)
		}
	}
}

// reading is the record that speaks for the seat: any blocked one, since a worker that
// needs the person holds the seat, else the root. ok is false when none reported.
func (p *programStatus) reading() (rec *statusRecord, ok bool) {
	for _, one := range p.records {
		if one.state == reportBlocked && (rec == nil || one.at.After(rec.at)) {
			rec = one
		}
	}
	if rec != nil {
		return rec, true
	}
	rec, ok = p.records[""]
	return rec, ok
}

// over is the seat's state once its program's own report is read. A screen that holds
// the seat for a person stays prompt, and a stale working record gives way to the screen.
func (p *programStatus) over(inferred string, quiet time.Duration) string {
	rec, ok := p.reading()
	switch {
	case !ok || inferred == statePrompt:
		return inferred
	case rec.state == reportBlocked:
		return statePrompt
	case rec.state == reportWorking && quiet >= reportedStale:
		return inferred
	case rec.state == reportWorking:
		return stateBusy
	}
	return stateIdle
}

// view is the speaking record for a client, or nil when the program has not reported.
func (p *programStatus) view() *reportedView {
	rec, ok := p.reading()
	if !ok {
		return nil
	}
	view := &reportedView{State: rec.state, Kind: rec.kind, App: rec.app, Title: rec.title,
		Msg: rec.msg, At: rec.at.UTC()}
	if rec.progress >= 0 {
		view.Progress = &rec.progress
	}
	return view
}

// statusProgress is an integer from 0 to 100, as digits and nothing else.
func statusProgress(value string) (int, bool) {
	if value == "" || len(value) > 3 || strings.Trim(value, "0123456789") != "" {
		return 0, false
	}
	number, err := strconv.Atoi(value)
	return number, err == nil && number <= 100
}

func validStatusKey(key string) bool {
	if key == "" || len(key) > maxStatusKey {
		return false
	}
	for _, c := range key {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

// validStatusValue is the value character set, which holds neither ':' nor ';'.
func validStatusValue(value string) bool {
	for _, c := range value {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
			strings.ContainsRune("_.,+/=-", c)) {
			return false
		}
	}
	return true
}

func validStatusSegment(seg string, extra string) bool {
	if seg == "" || len(seg) > maxStatusSeg {
		return false
	}
	for _, c := range seg {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
			strings.ContainsRune(extra, c)) {
			return false
		}
	}
	return true
}

func validStatusID(id string) bool {
	if id == "" || len(id) > maxStatusID {
		return false
	}
	segments := strings.Split(id, "/")
	if len(segments) > maxStatusDepth {
		return false
	}
	for _, seg := range segments {
		if !validStatusSegment(seg, "_.+-") {
			return false
		}
	}
	return true
}

// validStatusApp holds an empty value too, which is the same as no app.
func validStatusApp(app string) bool { return app != "" && validStatusSegment(app, "_.+-") }

// decodeStatusText reads a base64 UTF-8 value, empty when absent. ok is false when the
// report must be discarded: too long, not base64, not UTF-8, or holding a control.
func decodeStatusText(value string, maxEnc, maxDec int) (text string, ok bool) {
	if value == "" {
		return "", true
	}
	if len(value) > maxEnc || strings.Contains(value, "=") && len(value)%4 != 0 {
		return "", false
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(value, "="))
	if err != nil || len(raw) > maxDec || !utf8.Valid(raw) {
		return "", false
	}
	for _, c := range string(raw) {
		if c < 0x20 || c == 0x7f || c >= 0x80 && c < 0xa0 {
			return "", false
		}
	}
	// Direction overrides and other invisible formatting would mislead a reader.
	return strings.Map(func(c rune) rune {
		if unicode.Is(unicode.Cf, c) {
			return -1
		}
		return c
	}, string(raw)), true
}
