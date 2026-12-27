package main

import "regexp"

// codexAdapter, gooseAdapter and opencodeAdapter hold what aterm reads of each harness.
// A capability one lacks is left off, which reads as unknown.
type (
	codexAdapter    struct{}
	gooseAdapter    struct{}
	opencodeAdapter struct{}
)

var (
	codexHeld = []screenSignature{
		signature(screenPermission, `(?i)would you like to (run|make|allow)`),
		signature(screenPermission, `(?i)yes, proceed`),
		// The brew update menu codex draws before its prompt (COI-2361).
		signature(screenChoice, `(?i)update available\b`, `(?i)skip until next version`),
	}
	codexBusy = regexp.MustCompile(`(?i)esc to interrupt`)
	codexIdle = regexp.MustCompile(`(?m)^\s*› .*(\n.*){0,3}\n\s*\? for shortcuts`)
)

func (codexAdapter) heldScreens() []screenSignature { return codexHeld }
func (codexAdapter) busyMark() *regexp.Regexp       { return codexBusy }
func (codexAdapter) idleMark() *regexp.Regexp       { return codexIdle }

var (
	// cliclack marks a waiting prompt ◆ and an answered one ◇, which stays on screen.
	gooseHeld = []screenSignature{
		signature(screenPermission, `(?m)^◆\s+(Goose would like to call|Do you allow this tool call)`),
	}
	gooseIdle = regexp.MustCompile(`(?m)^>\s+Enter to send`)
)

func (gooseAdapter) heldScreens() []screenSignature { return gooseHeld }
func (gooseAdapter) busyMark() *regexp.Regexp       { return nil }
func (gooseAdapter) idleMark() *regexp.Regexp       { return gooseIdle }

// goose lists both as slash commands (goose-docs.ai/docs/guides/goose-cli-commands).
func (gooseAdapter) exitCommand() string  { return "/exit" }
func (gooseAdapter) clearCommand() string { return "/clear" }

var (
	opencodeHeld = []screenSignature{
		signature(screenPermission, `(?i)permission required`),
		signature(screenPermission, `(?i)allow once`),
	}
	opencodeBusy = regexp.MustCompile(`(?i)esc interrupt`)
	opencodeIdle = regexp.MustCompile(`ctrl\+p commands`)
)

func (opencodeAdapter) heldScreens() []screenSignature { return opencodeHeld }
func (opencodeAdapter) busyMark() *regexp.Regexp       { return opencodeBusy }
func (opencodeAdapter) idleMark() *regexp.Regexp       { return opencodeIdle }

func (opencodeAdapter) boxHolds(lines []string, text string) (readable, holds bool) {
	return opencodeBoxHolds(lines, text)
}
