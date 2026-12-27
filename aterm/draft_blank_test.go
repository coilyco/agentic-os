package main

import (
	"strings"
	"testing"
)

func TestWhitespaceAloneIsNotADraft(t *testing.T) {
	const nbsp = " "
	blank := map[string][]string{
		"spaces":               {"   "},
		"shift+enter newlines": {"\x1b[13;2u\x1b[13;2u"},
		"typed nbsp":           {nbsp + " "},
		"pasted blanks":        {"\x1b[200~ \r\t" + nbsp + "\x1b[201~"},
		"alt+enter after":      {" ", "\x1b\r"},
		"kitty alt+enter":      {" ", "\x1b[13;3u"},
		"backspaced to blanks": {" a", "\x7f"},
	}
	for name, chunks := range blank {
		for _, seat := range []string{"claude", "codex"} {
			s := keyed(seat, chunks...)
			if s.draft == 0 || s.mayHoldDraft() || s.unsentDraft() != draftNone {
				t.Errorf("%s on %s: count %d, holds %v", name, seat, s.draft, s.mayHoldDraft())
			}
			if !s.boxTouched() {
				t.Errorf("%s on %s: a typed command would still land behind it", name, seat)
			}
		}
	}
}

// A count that cannot say what the box holds is still a draft.
func TestWordsAndUnsureCountsStillHold(t *testing.T) {
	held := map[string][]string{
		"a word":                 {"  hi  "},
		"pasted word":            {"\x1b[200~ x\x1b[201~"},
		"cursor moved":           {" a", "\x1b[D", "\x7f"},
		"tab may have completed": {" ", "\t"},
	}
	for name, chunks := range held {
		if s := keyed("claude", chunks...); !s.mayHoldDraft() {
			t.Errorf("%s: did not hold, count %d tail %q", name, s.draft, string(s.keys.tail))
		}
	}
}

func TestACloseGoesThroughOverBlanksAndAClearDoesNot(t *testing.T) {
	rig := newClearRig(t)
	seat := rig.target("blank-drafted", "claude", rawEcho)
	rig.settle("blank-drafted")
	if err := seat.c.write(frame{Type: "input", Session: "blank-drafted", Data: []byte("  \x1b[13;2u ")}); err != nil {
		t.Fatalf("type blanks: %v", err)
	}
	seat.until("13;2u")
	was := closeTypingHold
	closeTypingHold = 0
	t.Cleanup(func() { closeTypingHold = was })
	reply, err := rig.tc.c.request(frame{Type: "clear", Target: "blank-drafted"})
	if err == nil || reply.Code != exitUsage || !strings.Contains(err.Error(), "blank lines") {
		t.Fatalf("a clear would be typed after the blanks, got %v (code %d)", err, reply.Code)
	}
	if _, err := closeFrame(t, rig.tc, frame{Target: "blank-drafted", Force: true}); err != nil {
		t.Fatalf("blanks must not keep a seat open: %v", err)
	}
	if strings.Contains(seat.output.String(), "/exit") {
		t.Fatalf("/exit was typed behind the blanks: %q", seat.output.String())
	}
}
