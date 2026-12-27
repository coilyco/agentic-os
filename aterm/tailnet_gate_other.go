//go:build !darwin

package main

// platformTailnetGate has nothing to hold back off macOS, where the CLI
// only talks to a tailscaled that is already running.
func platformTailnetGate() error { return nil }

// platformTailnetState has no read off macOS that leaves Tailscale untouched.
func platformTailnetState() string { return tailnetUnknown }
