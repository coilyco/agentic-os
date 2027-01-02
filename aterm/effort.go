package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// A seat's effort for one session (COI-6455). Only claude has a level, as the launch
// profiles say, so every other harness is refused by name. See references/seat-effort.md.

// effortLevels are the levels claude's /effort slider draws, in its order.
var effortLevels = []string{"low", "medium", "high", "xhigh", "max"}

const (
	keyLeft  = "\x1b[D"
	keyRight = "\x1b[C"
	// keySessionOnly is the slider's own "this session only" key. A typed level or
	// Enter saves to settings every seat reads, so neither is used.
	keySessionOnly = "s"
)

// effortRoles may set another seat's effort. A seat may always set its own.
var effortRoles = map[string]bool{"prod-director": true}

var (
	effortSlider = regexp.MustCompile(`(?i)\bs to use this session only\b`)
	// effortDone is claude's answer to that key, or the mark it leaves over the box.
	effortDone = func(level string) *regexp.Regexp {
		return regexp.MustCompile(`Set effort level to ` + level + ` \(this session only\)|[●◐○◉◑◒◓]\s+` + level + ` · /effort\s*$`)
	}
)

// effortWait bounds each screen the sequence waits for.
var effortWait = 6 * time.Second

// checkEffort says why a level or harness cannot take one, or nil. An empty seat is the
// role's own, which the launch stage checks once it has resolved it.
func checkEffort(seat, level string) error {
	if !slices.Contains(effortLevels, level) {
		return fmt.Errorf("effort %q: want one of %s", level, strings.Join(effortLevels, ", "))
	}
	if seat != "" && seat != "claude" {
		return fmt.Errorf("the %s harness takes no effort level, only claude does", seat)
	}
	return nil
}

// withLaunchEffort adds --effort to a launch's harness arguments once its seat is known.
func withLaunchEffort(seat, level string, extra []string) ([]string, error) {
	if err := checkEffort(seat, level); err != nil {
		return nil, err
	}
	if slices.Contains(extra, "--effort") {
		return nil, errors.New("--effort is named twice, once for the launch and once in the harness arguments")
	}
	return append([]string{"--effort", level}, extra...), nil
}

// effortKeys walks the slider from wherever it opens to level: every step left clamps at
// low, so the count of steps right is the level's own index.
func effortKeys(level string) []string {
	keys := make([]string, 0, 2*len(effortLevels))
	for range effortLevels {
		keys = append(keys, keyLeft)
	}
	for range slices.Index(effortLevels, level) {
		keys = append(keys, keyRight)
	}
	return keys
}

func newEffortCommand() *cli.Command {
	return &cli.Command{
		Name:          "effort",
		ShellComplete: completeSessionName,
		Usage:         "set a live claude seat's effort level for its current session only",
		ArgsUsage:     "<self|role|identity|session> <" + strings.Join(effortLevels, "|") + ">",
		Description: "The daemon drives claude's own /effort slider and presses its session-only key, so the level\n" +
			"never reaches the user settings the other seats and the next launch read. It is typed unstamped,\n" +
			"as input rather than as a message. `self` is the caller's own seat, found from its session token.\n" +
			"A seat may set only its own. The director role and the operator's client may set any seat's.\n" +
			"It refuses a seat on a prompt, one holding the operator's draft or recent typing, and any\n" +
			"harness but claude. `treehouse send --launch|--new --effort` opens a seat at a level instead.",
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 2 {
				return withExit(exitUsage, errors.New("treehouse effort needs a target and a level. `treehouse agents` lists the targets"))
			}
			name, level, err := effortTarget(cmd.Args().Get(0), cmd.Args().Get(1))
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.Root().Writer, "set %s to %s for this session only\n", name, level)
			return err
		},
	}
}

// effortTarget is the one path the CLI and the MCP tool share.
func effortTarget(target, level string) (string, string, error) {
	level = strings.TrimSpace(level)
	if err := checkEffort("", level); err != nil {
		return "", "", withExit(exitUsage, err)
	}
	c, err := dialDaemon(false)
	if err != nil {
		return "", "", withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, effortFeature) {
		return "", "", errors.New("the running treehouse daemon predates effort. It restarts on the upgraded binary after five idle minutes")
	}
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	request := frame{Type: "effort", Token: token, Effort: level}
	if target == closeSelfTarget {
		request.Self = true
	} else {
		request.Target = target
	}
	reply, err := c.request(request)
	if err != nil {
		if reply.Code != 0 {
			return "", "", withExit(reply.Code, err)
		}
		return "", "", err
	}
	return reply.Session, reply.Effort, nil
}

// effortSession sets one seat's effort for its session. See docs/aterm-daemon.md.
func (d *daemon) effortSession(cl *client, message frame) error {
	level := message.Effort
	if err := checkEffort("", level); err != nil {
		return withExit(exitUsage, err)
	}
	caller := d.byToken(message.Token)
	var (
		s   *ptySession
		ref string
	)
	if message.Self {
		if caller == nil {
			return withExit(exitUsage, errors.New("treehouse effort self needs a seat: no live session answers to this caller's token"))
		}
		s = caller
	} else {
		if cl.remote {
			if err := d.typingRefusal(cl, ""); err != nil {
				return err
			}
		}
		target, found, qualified := d.localTarget(message.Target)
		one, err := d.oneNamed(target, qualified)
		if err != nil {
			return err
		}
		s, ref = one, found
	}
	switch {
	case s == caller:
	case caller != nil && !effortRoles[caller.role]:
		return withExit(exitUsage, fmt.Errorf("the %s role may set only its own effort. `treehouse effort self <level>` does", caller.role))
	case caller == nil && d.clientDescendsFrom(cl, d.sessionRoots()):
		return withExit(exitUsage, errors.New("a process inside a session must present its session token to set another's effort"))
	}
	if err := d.staleTarget(caller, ref, s); err != nil && s != caller {
		return err
	}
	if err := checkEffort(s.seat, level); err != nil {
		return withExit(exitUsage, fmt.Errorf("%s: %w", s.name, err))
	}
	by := "the operator's client"
	if caller != nil {
		by = caller.name
	}
	d.logf("setting session %s to effort %s for %s", s.name, level, by)
	if err := s.setEffort(level); err != nil {
		return err
	}
	return cl.c.write(frame{Type: "effort_set", ID: message.ID, Session: s.name, Effort: level})
}

// setEffort drives the slider and reads claude's own answer back, so a level that did
// not take is an error and never a success. Busy is fine: claude takes /effort mid-turn.
func (s *ptySession) setEffort(level string) error {
	view := s.view()
	held := s.operatorHold(time.Now())
	s.mu.Lock()
	touched := s.boxTouched()
	s.mu.Unlock()
	switch {
	case view.State == statePrompt:
		return withExit(exitUsage, fmt.Errorf("%s sits on a prompt, and the keys would answer it", s.name))
	case held != "":
		return withExit(exitUsage, fmt.Errorf("%s holds %s, and /effort would submit it, so it stays", s.name, held))
	case touched:
		return withExit(exitUsage, fmt.Errorf("%s has spaces or blank lines in its box, which /effort would be typed after, so it stays", s.name))
	}
	// No message is typed into the seat while the slider is open.
	if !s.deliverMu.TryLock() {
		return withExit(exitUsage, fmt.Errorf("a message is being typed into %s, so its effort was not set, try again", s.name))
	}
	defer s.deliverMu.Unlock()
	if err := s.writeKeys("/effort"); err != nil {
		return err
	}
	time.Sleep(submitDelay)
	if err := s.writeKeys("\r"); err != nil {
		return err
	}
	if !s.waitScreen(effortSlider, effortWait) {
		// The slash command was typed and no slider drew. Esc closes whatever did.
		_ = s.writeKeys(keyEscape)
		return withExit(exitUsage, fmt.Errorf("%s drew no /effort slider within %s, so no key was sent to it", s.name, effortWait))
	}
	for _, key := range append(effortKeys(level), keySessionOnly) {
		if err := s.writeKeys(key); err != nil {
			return err
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !s.waitScreen(effortDone(level), effortWait) {
		_ = s.writeKeys(keyEscape)
		return withExit(exitUsage, fmt.Errorf("%s did not report effort %s for this session within %s", s.name, level, effortWait))
	}
	return nil
}

func (s *ptySession) writeKeys(keys string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.writePTY([]byte(keys))
}

// waitScreen polls the seat's screen for a match until limit.
func (s *ptySession) waitScreen(want *regexp.Regexp, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for {
		s.mu.Lock()
		var text []string
		if s.scr != nil {
			text = s.scr.text()
		}
		s.mu.Unlock()
		for _, line := range text {
			if want.MatchString(strings.TrimRight(line, " ")) {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}
