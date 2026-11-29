package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
)

const (
	sessionCommand = "_session"
	// An agent-compose older than the variable ignores it and still pauses.
	noPauseEnv = "AGENT_COMPOSE_NO_PAUSE"
)

var (
	sessionNoticeStyle  = lipgloss.NewStyle().Faint(true)
	sessionFailureStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1"))
)

// runSession is the inner half of the launch. Holding the window on a non-zero
// exit is why this exists rather than `-e`. See docs/aterm.md.
func runSession(options sessionOptions, stdin io.Reader, stdout, stderr io.Writer) int {
	argv := options.Argv
	if len(argv) == 0 {
		fmt.Fprintln(stderr, "aterm: "+sessionCommand+" needs a command after `--`")
		return 2
	}
	name := sessionName(options.Card.Name, options.Card.Role, options.Card.Instance)
	if options.Headless {
		return runHeadlessSession(options, name, stderr)
	}
	var daemon *conn
	// The card is drawn here, not by the launcher, and the work ahead of the
	// harness runs under it. See docs/aterm.md.
	underCard(stderr, func() {
		if options.Card.Format != "" {
			playCard(stdout, options.Card, options.Motion)
		}
	}, func(notice io.Writer) {
		if !options.Daemon {
			return
		}
		// A missing daemon costs messaging and every other client, never the
		// session. See docs/aterm-daemon.md.
		connected, err := dialDaemon(true)
		if err != nil {
			fmt.Fprintf(notice, "aterm: %v, so this session runs outside it and cannot take messages\n", err)
			return
		}
		daemon = connected
	}, func(notice io.Writer) {
		// Best-effort ahead of the harness. See docs/aterm.md.
		if options.Card.Seat == "claude" {
			updateClaude(exec.LookPath, func(name string, args ...string) ([]byte, error) {
				return exec.Command(name, args...).CombinedOutput()
			}, notice)
		}
	})
	if daemon != nil {
		defer daemon.Close()
		return runDaemonSession(daemon, options, name, stdout, stderr)
	}
	command := exec.Command(argv[0], argv[1:]...)
	command.Env = childEnviron(options)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	err := command.Run()
	if err == nil {
		if options.Hold {
			holdWindow(stdin, stdout, sessionNoticeStyle.Render("Session ended. Press Enter to close."))
		}
		return 0
	}
	code := 1
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
		if code < 0 {
			code = 1
		}
	default:
		fmt.Fprintf(stderr, "\naterm: start %s: %v\n", argv[0], err)
	}
	holdWindow(stdin, stdout, sessionFailureStyle.Render(
		fmt.Sprintf("Session failed (exit %d). Press Enter to close.", code),
	))
	return code
}

// underCard runs the steps beside the card. Their notices are held until the
// card is drawn, so none lands inside a frame, and print in step order.
func underCard(stderr io.Writer, card func(), steps ...func(notice io.Writer)) {
	notices := make([]bytes.Buffer, len(steps))
	var group sync.WaitGroup
	for index, step := range steps {
		group.Add(1)
		go func() {
			defer group.Done()
			step(&notices[index])
		}()
	}
	card()
	group.Wait()
	for index := range notices {
		_, _ = stderr.Write(notices[index].Bytes())
	}
}

// updateClaude runs `claude update`, silent on success. See docs/aterm.md.
func updateClaude(
	lookPath func(string) (string, error),
	combinedOutput func(string, ...string) ([]byte, error),
	stderr io.Writer,
) {
	if _, err := lookPath("claude"); err != nil {
		return
	}
	if output, err := combinedOutput("claude", "update"); err != nil {
		detail := strings.TrimSpace(string(output))
		if detail == "" {
			detail = err.Error()
		}
		fmt.Fprintln(stderr, sessionNoticeStyle.Render("aterm: claude update: "+detail))
	}
}

// holdWindow keeps the pane readable after the child is gone. A non-interactive
// stdin will never answer, so it prints and returns instead.
func holdWindow(stdin io.Reader, stdout io.Writer, notice string) {
	fmt.Fprintf(stdout, "\n%s\n", notice)
	file, ok := stdin.(*os.File)
	if !ok {
		return
	}
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return
	}
	reader := bufio.NewReader(file)
	_, _ = reader.ReadString('\n')
}

type sessionOptions struct {
	Hold   bool
	Daemon bool
	// Headless hands the harness to the daemon and exits, attaching nothing.
	Headless bool
	Motion   bool
	Card     sessionCard
	// CardPayload is the encoded card exactly as it arrived, so the session can
	// pass it on without re-encoding what it decoded.
	CardPayload string
	Argv        []string
}

// parseSessionArgs hand-parses because everything after the first `--` belongs
// to the child verbatim, including the child's own `--`.
func parseSessionArgs(argv []string) (sessionOptions, error) {
	options := sessionOptions{Motion: true}
	for index := 0; index < len(argv); index++ {
		switch value := argv[index]; value {
		case "--hold":
			options.Hold = true
		case "--no-motion":
			options.Motion = false
		case "--daemon":
			options.Daemon = true
		case "--headless":
			options.Headless = true
		case "--card":
			if index+1 >= len(argv) {
				return sessionOptions{}, fmt.Errorf("%s --card needs a value", sessionCommand)
			}
			index++
			card, err := decodeSessionCard(argv[index])
			if err != nil {
				return sessionOptions{}, err
			}
			options.Card = card
			options.CardPayload = strings.TrimSpace(argv[index])
		case "--":
			options.Argv = argv[index+1:]
			return options, nil
		default:
			return sessionOptions{}, fmt.Errorf(
				"%s has unsupported option %q",
				sessionCommand,
				strings.TrimSpace(value),
			)
		}
	}
	return sessionOptions{}, fmt.Errorf("%s needs a command after `--`", sessionCommand)
}

// runDaemonSession hands the harness to the daemon and attaches this window to
// it as one client among any others. See docs/aterm-daemon.md.
func runDaemonSession(daemon *conn, options sessionOptions, name string, stdout, stderr io.Writer) int {
	environ := childEnviron(options)
	cwd, _ := os.Getwd()
	rows, cols := 24, 80
	if width, height, err := term.GetSize(os.Stdout.Fd()); err == nil {
		rows, cols = height, width
	}
	// Anything unread now arrived before the session existed, so it is not
	// Kai's. A card's color query leaves its reply here. See docs/aterm-daemon.md.
	_ = flushInput(os.Stdin.Fd())
	pump := startPump(os.Stdin)
	_, err := daemon.request(frame{
		Type:     "spawn",
		Session:  name,
		Role:     options.Card.Role,
		Identity: options.Card.Name,
		Seat:     options.Card.Seat,
		Argv:     options.Argv,
		Env:      environ,
		Cwd:      cwd,
		Rows:     rows,
		Cols:     cols,
		Origin:   originWindow,
	})
	if err != nil {
		fmt.Fprintf(stderr, "\naterm: %v\n", err)
		return holdAttached(pump, stdout, 1, options.Hold)
	}
	result := attachReconnecting(daemon, name, pump, os.Stdout, false, stderr)
	if result.lost {
		fmt.Fprintf(stderr, "\r\naterm: lost the treehouse daemon for good, and %s with it\r\n", name)
	}
	return windowEnd(pump, stdout, result, options.Hold)
}

// windowEnd holds only a failure: a close ends at 143 as often as 0, and a window held
// on that outlived its seat (COI-3799).
func windowEnd(pump *inputPump, stdout io.Writer, result attachResult, hold bool) int {
	if endedOnPurpose(result.endedBy) {
		return result.code
	}
	return holdAttached(pump, stdout, result.code, hold)
}

// headlessSize is the terminal a headless session starts in, until a client
// attaches and resizes it.
const headlessRows, headlessCols = 50, 160

// runHeadlessSession spawns the harness in the daemon and returns without a
// client. With no window to fall back to, a missing daemon is a failure.
func runHeadlessSession(options sessionOptions, name string, stderr io.Writer) int {
	if !options.Daemon {
		fmt.Fprintln(stderr, "aterm: a headless session needs --daemon")
		return 2
	}
	daemon, err := dialDaemon(true)
	if err != nil {
		fmt.Fprintf(stderr, "treehouse: %v\n", err)
		return 1
	}
	defer daemon.Close()
	if options.Card.Seat == "claude" {
		updateClaude(exec.LookPath, func(name string, args ...string) ([]byte, error) {
			return exec.Command(name, args...).CombinedOutput()
		}, stderr)
	}
	cwd, _ := os.Getwd()
	_, err = daemon.request(frame{
		Type:     "spawn",
		Session:  name,
		Role:     options.Card.Role,
		Identity: options.Card.Name,
		Seat:     options.Card.Seat,
		Argv:     options.Argv,
		Env:      childEnviron(options),
		Cwd:      cwd,
		Rows:     headlessRows,
		Cols:     headlessCols,
		Origin:   originHeadless,
	})
	if err != nil {
		fmt.Fprintf(stderr, "treehouse: %v\n", err)
		return 1
	}
	return 0
}

func holdAttached(pump *inputPump, stdout io.Writer, code int, hold bool) int {
	switch {
	case code != 0:
		fmt.Fprintf(stdout, "\n%s\n", sessionFailureStyle.Render(
			fmt.Sprintf("Session failed (exit %d). Press Enter to close.", code)))
	case hold:
		fmt.Fprintf(stdout, "\n%s\n", sessionNoticeStyle.Render("Session ended. Press Enter to close."))
	default:
		return 0
	}
	pump.waitLine()
	return code
}

// childEnviron carries the resolved card for `treehouse card`, and skips
// agent-compose's Enter gate. See docs/aterm-daemon.md.
func childEnviron(options sessionOptions) []string {
	environ := append(os.Environ(), noPauseEnv+"=1")
	if options.CardPayload != "" {
		environ = append(environ, cardEnv+"="+options.CardPayload)
	}
	return environ
}
