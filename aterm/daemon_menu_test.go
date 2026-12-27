package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func recordedMenu(t *testing.T, name string) []string {
	t.Helper()
	return screenLines(t, "aterm/"+claudeScreens+"/"+name)
}

func frameTypes(frames []frame) string {
	types := make([]string, len(frames))
	for at, message := range frames {
		types[at] = message.Type + ":" + message.MenuID
	}
	return strings.Join(types, " ")
}

func TestReadMenuKeepsOneCardThroughItsOwnKeysAndSplitsTwo(t *testing.T) {
	s := &ptySession{name: "s", seat: "claude", stateNow: statePrompt}
	read := func(screen string) string { return frameTypes(s.readMenuLocked(recordedMenu(t, screen))) }
	sameCard := func(screen string) {
		t.Helper()
		if got := read(screen); strings.Contains(got, "menu_clear") || strings.HasPrefix(got, "menu:") {
			t.Fatalf("%s: frames %q, want the card kept", screen, got)
		}
	}
	for _, step := range []struct{ screen, want string }{
		{"q1.txt", "menu:m1"},
		{"q1.txt", ""},
		{"q3.txt", "menu_clear:m1 menu:m2"},
		{"q2-multi.txt", "menu_clear:m2 menu:m3"},
	} {
		if got := read(step.screen); got != step.want {
			t.Fatalf("%s: frames %q, want %q", step.screen, got, step.want)
		}
	}
	sent := s.menuNow.clone()
	if got := read("q2-next-row.txt"); got != "menu_change:m3" {
		t.Fatalf("highlight moved: frames %q, want menu_change:m3", got)
	}
	if sent.Cursor != 0 || s.menuNow.Cursor != 3 {
		t.Fatalf("cursor was %d when sent and %d now, want 0 and 3", sent.Cursor, s.menuNow.Cursor)
	}
	// The typed row fills as a person types into it, which is the same question.
	read("q1.txt")
	sameCard("q1-free-text-row.txt")
	sameCard("q1-typing-other.txt")
	s.stateNow = stateIdle
	if got := read("idle-ready.txt"); !strings.HasPrefix(got, "menu_clear:") || s.menuNow != nil {
		t.Fatalf("idle screen: frames %q, menu %v, want a menu_clear and no menu", got, s.menuNow)
	}
}

// answeredSeat shows a recorded menu and records the bytes it is typed.
func answeredSeat(t *testing.T, screen string) (client *testClient, menuID, typed string) {
	t.Helper()
	testDaemon(t)
	client = dialTest(t)
	shown, err := filepath.Abs(filepath.Join(claudeScreens, screen))
	if err != nil {
		t.Fatal(err)
	}
	typed = filepath.Join(t.TempDir(), "typed")
	client.spawn("eng-platform-menu-seat", "eng-platform", "Menu-Seat", "cat "+shown+"; stty raw -echo; cat > "+typed)
	if err := client.c.write(frame{Type: "subscribe", ID: "m", Channel: "menus"}); err != nil {
		t.Fatal(err)
	}
	nextFrame(t, client.c, "subscribed")
	return client, nextFrame(t, client.c, "menu").MenuID, typed
}

func waitTyped(t *testing.T, path string, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		raw, _ := os.ReadFile(path)
		if string(raw) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("seat was typed %q, want %q", raw, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestMenuAnswerTypesTheKeysTheDaemonReadAndNoOthers(t *testing.T) {
	client, id, typed := answeredSeat(t, "q1.txt")
	if err := client.c.write(frame{Type: "menu_answer", ID: "a", Session: "eng-platform-menu-seat", MenuID: id, Picks: []int{1}}); err != nil {
		t.Fatal(err)
	}
	if got := nextFrame(t, client.c, "menu_result"); got.State != "sent" || got.MenuID != id {
		t.Fatalf("result %+v, want sent for %s", got, id)
	}
	waitTyped(t, typed, keyDown+"\r")
}

func TestMenuAnswerRefusesAStaleMenuAndTextTheMenuDoesNotTake(t *testing.T) {
	client, id, typed := answeredSeat(t, "q1.txt")
	seat := "eng-platform-menu-seat"
	if err := client.c.write(frame{Type: "menu_answer", ID: "stale", Session: seat, MenuID: "m99", Picks: []int{0}}); err != nil {
		t.Fatal(err)
	}
	if got := nextFrame(t, client.c, "menu_result"); got.State != "menu_gone" {
		t.Fatalf("stale id: state %q, want menu_gone", got.State)
	}
	for name, bad := range map[string]frame{
		"text on a plain row":   {Picks: []int{0}, Text: "words"},
		"a pick off the menu":   {Picks: []int{9}},
		"two picks on a single": {Picks: []int{0, 1}},
		"a control character":   {Picks: []int{0}, Text: "a\rb"},
	} {
		bad.Type, bad.ID, bad.Session, bad.MenuID = "menu_answer", name, seat, id
		if err := client.c.write(bad); err != nil {
			t.Fatal(err)
		}
		if got := nextFrame(t, client.c, "error"); got.ID != name {
			t.Fatalf("%s: error for %q", name, got.ID)
		}
	}
	if raw, _ := os.ReadFile(typed); len(raw) != 0 {
		t.Fatalf("a refused answer typed %q", raw)
	}
}
