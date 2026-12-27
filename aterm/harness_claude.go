package main

import "regexp"

// claudeAdapter is every reader and driver word aterm holds for claude.
type claudeAdapter struct{}

// claudeHeld are claude's words while it waits on a person, tried in order. A reworded
// one reads unknown until added. They come from testdata/claude-screens.
var claudeHeld = []screenSignature{
	signature(screenPermission, `(?i)do you want to (proceed|make this edit|create|allow|run)`),
	// The menu and one server's page under it. A heading row, so the slash-command
	// hint "Manage MCP servers" never reads as the menu.
	signature(screenMCP, `(?m)^\s{0,4}MCP servers?$`, `(?i)esc to (close|go back)`),
	signature(screenResume, `(?m)^\s{0,4}Resume session\b`, `(?i)esc to close`),
	// A short terminal scrolls the heading away, and the footer stays on the last rows.
	signature(screenMCP, `(?i)enter to view`, `(?i)esc to close`),
	signature(screenResume, `(?i)enter to resume`, `(?i)esc to close`),
	signature(screenLogin, `(?i)select login method|paste code here if prompted|oauth error:|login successful|choose the text style that looks best`),
	signature(screenChoice, `(?i)enter to (select|confirm)`),
	// The review page that ends a multi-question AskUserQuestion draws no footer,
	// and Enter on it submits the answers. testdata/claude-screens/review.txt
	signature(screenChoice, `(?i)ready to submit your answers`),
	signature(screenChoice, `(?i)esc to cancel`),
}

// The claude spinner reads `(12m 25s · ↓ 44.5k tokens)`, read off a live session.
var claudeBusy = regexp.MustCompile(`(?i)esc to interrupt|\(\d+m? ?\d*s · [↑↓] [0-9.,]+k? tokens\)`)

// The ruled box (its rule may carry the seat name), the prompt's no-break space when
// the rule is lost, or the older box's hint. Cards use a plain space after ❯.
var claudeIdle = regexp.MustCompile(`(?m)^\s*─{8,}[^\n]*\n❯|^❯\x{a0}|\? for shortcuts`)

func (claudeAdapter) heldScreens() []screenSignature { return claudeHeld }
func (claudeAdapter) busyMark() *regexp.Regexp       { return claudeBusy }
func (claudeAdapter) idleMark() *regexp.Regexp       { return claudeIdle }

func (claudeAdapter) liveInputBox(text string) bool { return liveInputBox(text) }

func (claudeAdapter) notices(lines []string) ([]string, bool) { return claudeNotices(lines) }

func (claudeAdapter) screenSettings(lines []string) harnessView { return claudeScreenSettings(lines) }

func (claudeAdapter) backgroundCount(lines []string) (int, bool) {
	return claudeBackgroundCount(lines)
}

func (claudeAdapter) boxHolds(lines []string, text string) (readable, holds bool) {
	return claudeBoxHolds(lines, text)
}

func (claudeAdapter) exitCommand() string  { return "/exit" }
func (claudeAdapter) clearCommand() string { return "/clear" }
