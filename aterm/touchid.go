package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// touchIDScript asks LocalAuthentication via osascript. references/passkey-replica.md

//go:embed touchid.js
var touchIDScript string

// touchIDWait outlasts the script's own two minutes, so its timeout line is what arrives.
const touchIDWait = 130 * time.Second

// touchIDGate is the prompt a new daemon raises. TestMain swaps it, so no test can put a
// prompt on Kai's screen.
var touchIDGate = func(reason string) error { return touchIDPrompt(reason, false) }

var errNoTouchID = errors.New("this host has no Touch ID, so a personal host cannot prove Kai is here")

// touchIDPrompt raises Touch ID, reason read after macOS's "is trying to". quiet allows
// no interaction, so it fails at once, which lets a test reach the framework unseen.
func touchIDPrompt(reason string, quiet bool) error {
	if runtime.GOOS != "darwin" {
		return errNoTouchID
	}
	ctx, cancel := context.WithTimeout(context.Background(), touchIDWait)
	defer cancel()
	args := []string{"-l", "JavaScript", "-", reason}
	if quiet {
		args = append(args, "quiet")
	}
	command := exec.CommandContext(ctx, "osascript", args...)
	command.Stdin = strings.NewReader(touchIDScript)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		return fmt.Errorf("osascript: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	switch answer := strings.TrimSpace(string(out)); {
	case answer == "ok":
		return nil
	case answer == "timeout":
		return errors.New("nobody answered Touch ID within two minutes")
	default:
		return errors.New(strings.TrimPrefix(answer, "refused: "))
	}
}
