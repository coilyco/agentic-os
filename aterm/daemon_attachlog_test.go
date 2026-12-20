package main

import "testing"

func TestAnAttachLogsWhatItReplayed(t *testing.T) {
	logs := &lineCapture{}
	s, _ := sizedSession(t)
	s.d = newDaemon(logs.logf)
	s.scrollback, s.outputOffset = []byte("on screen"), 9
	s.d.sessions[s.name] = s
	c, _ := pipeConn(t)
	cl := &client{c: c, owned: map[string]bool{}, attached: map[string]*ptySession{}}

	for _, from := range []int64{0, 3, 9} {
		if err := s.d.handle(cl, frame{Type: "attach", Session: s.name, Replay: true, Offset: from}); err != nil {
			t.Fatalf("attach from %d: %v", from, err)
		}
	}
	want := []string{
		"attach: session=claude-a device=local replay=true from=0 bytes=9 failed=false",
		"attach: session=claude-a device=local replay=true from=3 bytes=6 failed=false",
		"attach: session=claude-a device=local replay=true from=9 bytes=0 failed=false",
	}
	got := logs.with("attach: ")
	if len(got) != len(want) {
		t.Fatalf("logged %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}
