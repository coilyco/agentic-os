package main

// Answers seat_hints, the slash commands a composer completes after `/` (COI-5992).
// The frame: tooling-aterm-client/references/compose.md.

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	seatHintsFeature = "seat-hints"
	maxHintCommands  = 500
	maxHintSummary   = 80
)

// slashName is what a command may be called. A name outside it is dropped, since the
// composer types it into a seat.
var slashName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

type slashCommand struct {
	Name    string `json:"name"`
	Arg     string `json:"arg,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// seatHints is the reply. Servers stays empty: /mcp takes a server name only after
// reconnect, enable or disable, so no command carries a server arg (COI-5992).
type seatHints struct {
	Commands []slashCommand `json:"commands"`
	Servers  []string       `json:"servers"`
}

// slashCommander is the built-in slash commands a harness answers, from its docs.
type slashCommander interface{ slashCommands() []slashCommand }

// slashDirs is where a harness keeps skills and command files, by the seat's config dir
// and working directory. Nil reads as none.
type slashDirs interface {
	slashDirs(configDir, cwd string) (skills, commands []string)
}

// hintsFor is the commands a seat's harness offers: its built-ins, then the skills and
// command files on disk, by name. A harness aterm has no adapter for offers none.
func hintsFor(seat, configDir, cwd string) seatHints {
	hints := seatHints{Commands: []slashCommand{}, Servers: []string{}}
	seen := map[string]bool{}
	add := func(command slashCommand) {
		if slashName.MatchString(command.Name) && !seen[command.Name] && len(hints.Commands) < maxHintCommands {
			seen[command.Name] = true
			hints.Commands = append(hints.Commands, command)
		}
	}
	if built, ok := capability[slashCommander](seat); ok {
		for _, command := range built.slashCommands() {
			add(command)
		}
	}
	if dirs, ok := capability[slashDirs](seat); ok {
		skills, commands := dirs.slashDirs(configDir, cwd)
		for _, dir := range skills {
			for _, command := range skillCommands(dir) {
				add(command)
			}
		}
		for _, dir := range commands {
			for _, command := range commandFiles(dir) {
				add(command)
			}
		}
	}
	slices.SortStableFunc(hints.Commands, func(a, b slashCommand) int { return strings.Compare(a.Name, b.Name) })
	return hints
}

var descriptionLine = regexp.MustCompile(`(?m)^description:[ \t]*(\S.*)$`)

// summaryOf is the first line of a file's frontmatter description, cut to fit a menu row.
// A block scalar (`>` or `|`) has no first line to take, so it reads as none.
func summaryOf(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	head := make([]byte, 2048)
	n, _ := file.Read(head)
	match := descriptionLine.FindSubmatch(head[:n])
	if match == nil {
		return ""
	}
	text := strings.Trim(strings.TrimSpace(string(match[1])), `"'`)
	if text == "" || text[0] == '>' || text[0] == '|' || !utf8.ValidString(text) {
		return ""
	}
	if runes := []rune(text); len(runes) > maxHintSummary {
		text = string(runes[:maxHintSummary-1]) + "…"
	}
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, text)
}

// skillCommands is one command per directory under dir that holds a SKILL.md. A link is
// followed, since skills are often links into a shared catalog.
func skillCommands(dir string) []slashCommand {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var found []slashCommand
	for _, entry := range entries {
		file := filepath.Join(dir, entry.Name(), "SKILL.md")
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			found = append(found, slashCommand{Name: entry.Name(), Summary: summaryOf(file)})
		}
	}
	return found
}

// commandFiles is one command per .md file directly under dir, named without the suffix.
func commandFiles(dir string) []slashCommand {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var found []slashCommand
	for _, entry := range entries {
		name, isMarkdown := strings.CutSuffix(entry.Name(), ".md")
		file := filepath.Join(dir, entry.Name())
		if info, err := os.Stat(file); isMarkdown && err == nil && info.Mode().IsRegular() {
			found = append(found, slashCommand{Name: name, Summary: summaryOf(file)})
		}
	}
	return found
}

// seatEntry is the ledger record of a live session, or a bare one when none is kept.
func (d *daemon) seatEntry(s *ptySession) ledgerEntry {
	if d.ledgerDir != "" {
		for _, entry := range readLedger(d.ledgerDir) {
			if entry.Name == s.name && entry.Started.Equal(s.started) {
				return entry
			}
		}
	}
	return ledgerEntry{Name: s.name, Seat: s.seat}
}

// seatHints answers seat_hints off the read loop. Read-only, and nothing in it is secret.
func (d *daemon) seatHints(cl *client, message frame) error {
	s, err := d.oneTarget(firstNonEmpty(message.Session, message.Target))
	if err != nil {
		return withReason(reasonSessionUnknown, err)
	}
	if s.kind == kindTerminal {
		return withReason(reasonSessionUnknown, errors.New("a terminal runs no harness, so name a seat"))
	}
	go func() {
		entry := d.seatEntry(s)
		hints := hintsFor(s.seat, entry.dir("CLAUDE_CONFIG_DIR", ".claude"), s.workingDir())
		_ = cl.c.write(frame{Type: "seat_hints", ID: message.ID, Session: s.name, Hints: &hints})
	}()
	return nil
}
