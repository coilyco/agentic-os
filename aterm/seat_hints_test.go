package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeUnder(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, body := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func hintNames(hints seatHints) []string {
	var names []string
	for _, command := range hints.Commands {
		names = append(names, command.Name)
	}
	return names
}

func TestAClaudeSeatOffersItsBuiltinsSkillsAndCommandFiles(t *testing.T) {
	config, cwd := t.TempDir(), t.TempDir()
	writeUnder(t, config, map[string]string{
		"skills/ship-it/SKILL.md":  "---\nname: ship-it\ndescription: \"Land the change\"\n---\nbody",
		"skills/folded/SKILL.md":   "---\ndescription: >\n  folded text\n---\n",
		"skills/no-skill/notes.md": "not a skill",
		"skills/clear/SKILL.md":    "---\ndescription: shadows a builtin\n---\n",
		"skills/bad name/SKILL.md": "---\ndescription: a name with a space\n---\n",
		"commands/deploy.md":       "---\ndescription: Deploy it\n---\n",
		"commands/readme.txt":      "not markdown",
	})
	writeUnder(t, cwd, map[string]string{".claude/skills/project-only/SKILL.md": "---\ndescription: from the project\n---\n"})
	hints := hintsFor("claude", config, cwd)
	for _, want := range []string{"mcp", "clear", "ship-it", "folded", "deploy", "project-only"} {
		if !slices.Contains(hintNames(hints), want) {
			t.Errorf("%q is missing from %v", want, hintNames(hints))
		}
	}
	for _, absent := range []string{"no-skill", "bad name", "readme", "readme.txt"} {
		if slices.Contains(hintNames(hints), absent) {
			t.Errorf("%q should not be offered", absent)
		}
	}
	if !slices.IsSorted(hintNames(hints)) || len(hintNames(hints)) != len(slices.Compact(hintNames(hints))) {
		t.Errorf("names are not sorted and unique: %v", hintNames(hints))
	}
	byName := map[string]slashCommand{}
	for _, command := range hints.Commands {
		byName[command.Name] = command
	}
	if got := byName["ship-it"].Summary; got != "Land the change" {
		t.Errorf("a quoted description reads %q", got)
	}
	if got := byName["folded"].Summary; got != "" {
		t.Errorf("a block scalar has no first line, but read %q", got)
	}
	if got := byName["clear"].Summary; got != "Start a new conversation" {
		t.Errorf("a skill named like a builtin replaced it: %q", got)
	}
	if byName["mcp"].Arg != "" || hints.Servers == nil || len(hints.Servers) != 0 {
		t.Errorf("mcp takes a server name only after a subcommand, so no arg and no servers: %+v", hints)
	}
}

func TestAHarnessWithNoAdapterOffersNothingButStillAnswers(t *testing.T) {
	hints := hintsFor("goose", t.TempDir(), t.TempDir())
	if hints.Commands == nil || len(hints.Commands) != 0 || hints.Servers == nil {
		t.Fatalf("want empty lists that encode as [], got %+v", hints)
	}
}

func TestALongDescriptionIsCutToOneMenuRow(t *testing.T) {
	config := t.TempDir()
	writeUnder(t, config, map[string]string{"skills/wordy/SKILL.md": "---\ndescription: " + strings.Repeat("word ", 60) + "\n---\n"})
	for _, command := range hintsFor("claude", config, "").Commands {
		if command.Name == "wordy" && len([]rune(command.Summary)) > maxHintSummary {
			t.Fatalf("summary is %d runes", len([]rune(command.Summary)))
		}
	}
}

func TestSeatHintsIsAdvertisedAndAnswersASeatByName(t *testing.T) {
	testDaemon(t)
	client := dialTest(t)
	if features := client.c.features; !slices.Contains(features, seatHintsFeature) {
		t.Fatalf("the welcome should offer %s: %v", seatHintsFeature, features)
	}
	config := t.TempDir()
	writeUnder(t, config, map[string]string{"skills/from-the-seat/SKILL.md": "---\ndescription: Listed from the seat's own dir\n---\n"})
	_, err := client.c.request(frame{
		Type: "spawn", Session: "hint-seat", Role: "eng-platform", Identity: "hint-seat", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", "sleep 30"}, Env: append(os.Environ(), "CLAUDE_CONFIG_DIR="+config), Cwd: "/", Rows: 24, Cols: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := client.c.request(frame{Type: "seat_hints", Session: "hint-seat"})
	if err != nil || reply.Hints == nil {
		t.Fatalf("reply %+v, err %v", reply, err)
	}
	if !slices.Contains(hintNames(*reply.Hints), "from-the-seat") || !slices.Contains(hintNames(*reply.Hints), "mcp") {
		t.Fatalf("hints: %v", hintNames(*reply.Hints))
	}
	if refused, err := client.c.request(frame{Type: "seat_hints", Session: "no-such-seat"}); err == nil || refused.Reason != reasonSessionUnknown {
		t.Fatalf("an unknown seat: reason %q, err %v", refused.Reason, err)
	}
}
