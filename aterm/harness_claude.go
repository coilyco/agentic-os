package main

import (
	"path/filepath"
	"regexp"
	"slices"
)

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

// claudeBuiltins are the commands Claude Code lists at code.claude.com/docs/en/commands.
// Its own /help is the other source, and neither is readable from outside the process.
var claudeBuiltins = []slashCommand{
	{Name: "add-dir", Summary: "Add a working directory"},
	{Name: "clear", Summary: "Start a new conversation"},
	{Name: "compact", Summary: "Summarize the conversation to free context"},
	{Name: "config", Summary: "Open settings"},
	{Name: "context", Summary: "Show context usage"},
	{Name: "copy", Summary: "Copy the last reply"},
	{Name: "cost", Summary: "Show session cost"},
	{Name: "diff", Summary: "Review the working tree changes"},
	{Name: "doctor", Summary: "Check the setup"},
	{Name: "exit", Summary: "Exit"},
	{Name: "export", Summary: "Export the conversation as text"},
	{Name: "feedback", Summary: "Send product feedback"},
	{Name: "help", Summary: "Show help"},
	{Name: "hooks", Summary: "View hook configuration"},
	{Name: "ide", Summary: "Manage IDE integrations"},
	{Name: "init", Summary: "Start a CLAUDE.md"},
	{Name: "login", Summary: "Sign in"},
	{Name: "logout", Summary: "Sign out"},
	{Name: "mcp", Summary: "Manage MCP servers"},
	{Name: "memory", Summary: "Edit memory files"},
	{Name: "model", Summary: "Switch the model"},
	{Name: "permissions", Summary: "Manage tool permission rules"},
	{Name: "plugin", Summary: "Manage plugins"},
	{Name: "rename", Summary: "Rename the session"},
	{Name: "resume", Summary: "Resume a conversation"},
	{Name: "rewind", Summary: "Rewind the conversation or code"},
	{Name: "skills", Summary: "List skills"},
	{Name: "status", Summary: "Show version, model and account"},
	{Name: "statusline", Summary: "Configure the status line"},
	{Name: "tasks", Summary: "View background work"},
	{Name: "theme", Summary: "Change the color theme"},
	{Name: "usage", Summary: "Show usage and limits"},
}

func (claudeAdapter) slashCommands() []slashCommand { return slices.Clone(claudeBuiltins) }

// slashDirs reads the user's config dir and the project's .claude, the two places a
// skill or command file loads from at launch.
func (claudeAdapter) slashDirs(configDir, cwd string) (skills, commands []string) {
	roots := []string{configDir}
	if cwd != "" {
		roots = append(roots, filepath.Join(cwd, ".claude"))
	}
	for _, root := range roots {
		skills = append(skills, filepath.Join(root, "skills"))
		commands = append(commands, filepath.Join(root, "commands"))
	}
	return skills, commands
}
