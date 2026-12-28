package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

var (
	// witnessAfter is how long the screen alone gets to show a message before the seat's
	// own transcript file is asked, and witnessEvery how often it is asked after.
	witnessAfter = 3 * time.Second
	witnessEvery = 3 * time.Second
)

// witnessTail is how much of the end of a transcript file is read, and witnessSkew how
// far before the message went in a record may be stamped (the two clocks are one host's).
const (
	witnessTail = 2 << 20
	witnessSkew = 2 * time.Second
)

// transcriptHolds is whether the seat's own transcript records text as sent since the
// message began going in. A viewport that scrolls cannot lose it from there.
func (s *ptySession) transcriptHolds(text string, since time.Time) bool {
	path, err := transcriptPath(s.d.seatEntry(s))
	if err != nil {
		return false
	}
	return fileRecordsSent(path, text, since)
}

// fileRecordsSent reads the end of a claude transcript for a user or queued record
// stamped at or after since whose text ends the way text does, whitespace aside.
func fileRecordsSent(path, text string, since time.Time) bool {
	tail := []rune(squeeze(text))
	if len(tail) == 0 {
		return false
	}
	want := string(tail[max(len(tail)-40, 0):])
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false
	}
	reader := bufio.NewReader(file)
	if info.Size() > witnessTail {
		if _, err := file.Seek(info.Size()-witnessTail, io.SeekStart); err != nil {
			return false
		}
		reader.Reset(file)
		// The first line is cut mid-record.
		if _, err := reader.ReadBytes('\n'); err != nil {
			return false
		}
	}
	for {
		line, err := reader.ReadBytes('\n')
		if recordSent(line, want, since.Add(-witnessSkew)) {
			return true
		}
		if err != nil {
			return false
		}
	}
}

// recordSent is whether one transcript line is a user message or a queued one that was
// stamped at or after since and whose text holds want once squeezed.
func recordSent(line []byte, want string, since time.Time) bool {
	var record struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Content   json.RawMessage
		Message   struct{ Content json.RawMessage }
	}
	if json.Unmarshal(line, &record) != nil || (record.Type != "user" && record.Type != "queue-operation") {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, record.Timestamp)
	if err != nil || at.Before(since) {
		return false
	}
	for _, raw := range []json.RawMessage{record.Content, record.Message.Content} {
		if strings.Contains(squeeze(contentText(raw)), want) {
			return true
		}
	}
	return false
}

// contentText is a record's content as words: a string, or the text blocks of a list.
func contentText(raw json.RawMessage) string {
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return plain
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var words strings.Builder
	for _, block := range blocks {
		if block.Type == "text" {
			words.WriteString(block.Text)
		}
	}
	return words.String()
}
