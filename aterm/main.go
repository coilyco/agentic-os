// Command aterm launches one composed agent session in its own branded window.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coilyco/agentic-os/aos-cli/roles"
	"github.com/urfave/cli/v3"
)

var version = "dev"

// commandName is the one name the binary answers to. The aterm and treehouse names
// ended with the alias window (COI-4022).
const commandName = "treectl"

const (
	defaultExpression  = "acting"
	defaultOverlayBin  = "agent-compose"
	defaultAOSBin      = "aos"
	defaultTerminalBin = "kitty"
	defaultATermBin    = commandName
	// An agent session is the window's whole job, so it opens at the size that
	// job needs. kitty's own default font is 11.0. See docs/aterm.md.
	defaultStartAs       = "fullscreen"
	defaultFontSize      = "14.5"
	defaultWorkingEnvVar = "PROJECTS_ROOT"
)

type commandDeps struct {
	lookPath func(string) (string, error)
	output   func(context.Context, string, ...string) ([]byte, error)
	run      func(context.Context, string, ...string) error
	spawn    func(context.Context, string, ...string) error
	// headless runs the session stage to completion, which is its spawn frame.
	headless func(context.Context, string, ...string) error
	self     func() (string, error)
	pick     func(rosterDocument) (string, string, error)
	tty      func() bool
	// claim settles a launch's pool name, peek without holding it. An unreachable
	// daemon answers base, so the spawn's refusal of a live name is the backstop.
	claim func(base string, peek bool) string
	// ledger is the resume records a new seat's name must not collide with, nil for none.
	ledger func() []ledgerEntry
	// roles is the role list. Nil reads the embedded roles.json.
	roles func() (roles.Document, error)
	// authorize asks the daemon whether this seat may open a seat of the role (COI-6487).
	// Nil asks nothing.
	authorize func(role string) error
	// notice carries the slow-call line. A nil writer stays silent, which is
	// what a test wants unless it is asserting on the notice itself.
	notice io.Writer
}

func systemDeps() commandDeps {
	return commandDeps{
		lookPath: exec.LookPath,
		output: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			raw, err := exec.CommandContext(ctx, name, args...).Output()
			if err == nil {
				return raw, nil
			}
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				if detail := strings.TrimSpace(string(exitErr.Stderr)); detail != "" {
					if exitErr.ExitCode() == exitCrossRole {
						return nil, withExit(exitCrossRole, fmt.Errorf("%s", detail))
					}
					return nil, fmt.Errorf("%s", detail)
				}
			}
			return nil, err
		},
		run: func(ctx context.Context, name string, args ...string) error {
			return exec.CommandContext(ctx, name, args...).Run()
		},
		spawn: func(_ context.Context, name string, args ...string) error {
			return spawnWindow(name, args)
		},
		headless: func(_ context.Context, name string, args ...string) error {
			return runHeadlessStage(name, args)
		},
		self:   os.Executable,
		pick:   pickRoleAndSeat,
		tty:    func() bool { return interactiveTTY(os.Stdin, os.Stdout) },
		claim:  claimPoolName,
		ledger: func() []ledgerEntry { return readLedger(ledgerDir()) },
		notice: os.Stderr,

		authorize: authorizeLaunch,
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == sessionCommand {
		options, err := parseSessionArgs(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "treehouse:", err)
			os.Exit(exitUsage)
		}
		options.Motion = options.Motion && cardMotionWanted(os.Stdout, false)
		os.Exit(runSession(options, os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == ghExecCommand {
		// Before the parser: gh's own flags, --repo included, are not aterm's.
		os.Exit(runGhExec(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == gitCredentialCommand {
		// Before the parser: git appends get, store or erase and pipes attributes in.
		os.Exit(runGitCredential(os.Args[2:], os.Stdin, os.Stdout, os.Stderr, func(repo string) (string, error) {
			return requestGithubToken(repo, true)
		}))
	}
	if len(os.Args) > 1 && os.Args[1] == sudoApproveCommand {
		// Before the parser and the daemon dial: a root PAM shim runs it inside sudo.
		os.Exit(runSudoApprove(os.Args[2:], os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == holdCommand {
		os.Exit(runHoldVerb(os.Args[2:]))
	}
	if err := newCommand(systemDeps()).Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "treehouse:", err)
		os.Exit(exitCodeFor(err))
	}
}

func defaultWorkingDirectory() string {
	// Inside a shadow both of the below resolve under the session home, where
	// nothing is checked out. agentic-os#1460
	if launch := readCanonicalLaunch(); launch.inShadow() && launch.complete() {
		return launch.Projects
	}
	if projectsRoot := strings.TrimSpace(os.Getenv(defaultWorkingEnvVar)); projectsRoot != "" {
		return projectsRoot
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "projects")
}

func newCommand(deps commandDeps) *cli.Command {
	return &cli.Command{
		Name:      commandName,
		Usage:     "launch one composed agent session in its own branded window",
		ArgsUsage: "[role] [seat] [-- harness arguments...]",
		Description: "With no role, treectl asks. It validates the role and seat against the\n" +
			"live Agent Compose roster before opening anything, and the window it\n" +
			"opens runs the same native session `acompose` runs in place.",
		Version:               version,
		EnableShellCompletion: true,
		ShellComplete: func(ctx context.Context, cmd *cli.Command) {
			completeInvocation(ctx, deps, cmd)
		},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "expression",
				Value: defaultExpression,
				Usage: "caller-supplied renderer expression",
			},
			&cli.StringFlag{Name: "task-title", Usage: "repository or issue label for the window title"},
			&cli.StringFlag{
				Name:  "start-as",
				Value: defaultStartAs,
				Usage: "kitty window state at open: normal, maximized, or fullscreen",
			},
			&cli.StringFlag{
				Name:  "font-size",
				Value: defaultFontSize,
				Usage: "kitty font size for the session window",
			},
			&cli.StringFlag{
				Name:  "working-directory",
				Value: defaultWorkingDirectory(),
				Usage: "agent working directory (defaults to the projects root)",
			},
			&cli.BoolFlag{
				Name:  "list",
				Usage: "print the live roster and exit",
			},
			&cli.BoolFlag{
				Name:  "no-motion",
				Usage: "skip the identity card animation, for a recording or a log",
			},
			&cli.BoolFlag{
				Name:  "no-creature",
				Usage: "leave the window background flat, without the role's creature behind the session",
			},
			&cli.BoolFlag{
				Name:  "json",
				Usage: "machine-readable output, with --list or --dry-run",
			},
			&cli.BoolFlag{
				Name:  "headless",
				Usage: "run the session in the treehouse daemon with no window, to type into from a client or `treectl attach`. Defaults to ATERM_HEADLESS, from the environment or daemon.env",
			},
			&cli.StringFlag{
				Name:  "effort",
				Usage: "open the seat at this effort level (" + strings.Join(effortLevels, ", ") + ") for this session only, over the role's own. claude only",
			},
			&cli.StringFlag{
				Name:  "identity",
				Usage: "answer to this name of the role's, its own or an adjective before it, not a drawn one",
			},
			&cli.StringFlag{
				Name:  "prefer-identity",
				Usage: "answer to this name if it is still the role's and free, as a resume does, else draw one",
			},
			&cli.StringFlag{
				Name:  "shadow-id",
				Usage: "name the session shadow with this code, which a resume reuses to land in the old directory",
			},
			&cli.BoolFlag{
				Name:  "hold",
				Usage: "keep the window open after a clean exit (a failure always holds)",
			},
			&cli.BoolFlag{
				Name:    "no-stable-name",
				Usage:   "keep the name Agent Compose gives a claude session",
				Sources: cli.EnvVars("ATERM_NO_STABLE_NAME"),
			},
			&cli.BoolFlag{
				Name:  "dry-run",
				Usage: "print the resolved identity and launch plan without opening a window",
			},
			&cli.StringFlag{
				Name:    "agent-compose-bin",
				Value:   defaultOverlayBin,
				Sources: cli.EnvVars("AGENT_COMPOSE_BIN"),
			},
			&cli.StringFlag{
				Name:    "aos-bin",
				Value:   defaultAOSBin,
				Sources: cli.EnvVars("AOS_BIN"),
			},
			&cli.StringFlag{
				Name:    "terminal-bin",
				Value:   defaultTerminalBin,
				Usage:   "terminal to open the window with (kitty's flag dialect)",
				Sources: cli.EnvVars(terminalBinEnv, "KITTY_BIN"),
			},
		},
		Commands: []*cli.Command{
			{
				Name:  "doctor",
				Usage: "preflight the whole launch chain and say what would stop a window",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return runDoctor(ctx, deps, cmd)
				},
			},
			newCardCommand(),
			newBundlesCommand(deps),
			newFocusCommand(deps),
			newPaneCommand(deps),
			newDaemonCommand(),
			newVAPIDCommand(),
			newAttachCommand(),
			newResumeCommand(),
			newBypassCommand(),
			newSendCommand(),
			newCloseCommand(),
			newStageCommand(),
			newStatusCommand(),
			newReplyCommand(),
			newTranscriptCommand(),
			newClearCommand(),
			newEffortCommand(),
			newDropCommand(),
			newDraftCommand(),
			newQueueCommand(),
			newRedirectCommand(),
			newReloadCommand(),
			newActivityCommand(),
			newProcsCommand(),
			newTimerCommand(),
			newWatchCommand(),
			newWidgetCommand(),
			newSessionSizeCommand(),
			newHostCommand(),
			newOpenCommand(),
			newLoginCommand(),
			newArtifactCommand(),
			newPageCommand(),
			newShowCommand(),
			newPasskeyCommand(),
			newTreehouseCommand(),
			newAskCommand(),
			newGrantCommand(),
			newGrantFoldersCommand(),
			newAgentsCommand(),
			newSweepCommand(),
			newBrowserCommand(),
			newGithubTokenCommand(),
			newMCPCommand(),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return runLaunch(ctx, deps, cmd)
		},
	}
}

func runLaunch(ctx context.Context, deps commandDeps, cmd *cli.Command) error {
	stdout := cmd.Root().Writer
	agentCompose, err := requireBinary(deps.lookPath, cmd.String("agent-compose-bin"))
	if err != nil {
		return fmt.Errorf("agent-compose binary: %w", err)
	}
	roster, err := loadRoster(deps)
	if err != nil {
		return err
	}
	if cmd.Bool("json") && !cmd.Bool("list") && !cmd.Bool("dry-run") {
		return withExit(exitUsage, fmt.Errorf("--json applies to --list and --dry-run"))
	}
	if cmd.Bool("list") {
		if cmd.Bool("json") {
			listed := listRosterWithProfiles(ctx, deps, cmd.String("aos-bin"), roster, cmd.Root().ErrWriter)
			return writeRosterJSON(stdout, listed)
		}
		return writeRoster(stdout, roster)
	}
	// Ahead of the working directory, which fails on the same root cause and
	// reports it as a symptom. --dry-run opens no window. See docs/aterm.md.
	if !cmd.Bool("dry-run") {
		if err := refuseNestedLaunch(); err != nil {
			return err
		}
		if err := refuseDroppedOverrides(os.Environ()); err != nil {
			return err
		}
		for _, standIn := range droppedStandIns(os.Getenv("PATH"), readCanonicalLaunch()) {
			fmt.Fprintf(cmd.Root().ErrWriter,
				"treehouse: %s is under this session's shadow, so the launch drops it from PATH\n", standIn)
		}
	}
	cwd, err := launchWorkingDirectory(cmd.IsSet("working-directory"), cmd.String("working-directory"))
	if err != nil {
		return withExit(exitUsage, err)
	}
	role, seat, extra, err := resolveInvocation(
		ctx, deps, cmd.String("aos-bin"), roster, cmd.Args().Slice(),
	)
	if err != nil {
		return err
	}
	if level := strings.TrimSpace(cmd.String("effort")); level != "" {
		if extra, err = withLaunchEffort(seat, level, extra); err != nil {
			return withExit(exitUsage, err)
		}
	}
	if !cmd.Bool("dry-run") {
		if err := seatRoomOnDaemon(role); err != nil {
			return err
		}
	}
	if err := validateWindow(cmd.String("start-as"), cmd.String("font-size")); err != nil {
		return err
	}
	request := launchRequest{
		Role:             role,
		Seat:             seat,
		Expression:       strings.TrimSpace(cmd.String("expression")),
		TaskTitle:        cmd.String("task-title"),
		WorkingDirectory: cwd,
		StartAs:          strings.TrimSpace(cmd.String("start-as")),
		FontSize:         strings.TrimSpace(cmd.String("font-size")),
		AgentComposeBin:  cmd.String("agent-compose-bin"),
		AOSBin:           cmd.String("aos-bin"),
		TerminalBin:      cmd.String("terminal-bin"),
		NoMotion:         cmd.Bool("no-motion"),
		Extra:            extra,
		Hold:             cmd.Bool("hold"),
		Headless:         headlessFor(cmd),
		StableName:       !cmd.Bool("no-stable-name"),
	}
	if seat == "claude" {
		request.Conversation = newConversationID()
	}
	aos, err := requireBinary(deps.lookPath, request.AOSBin)
	if err != nil {
		return fmt.Errorf("aos binary: %w", err)
	}
	self, err := deps.self()
	if err != nil {
		return fmt.Errorf("resolve the treehouse executable: %w", err)
	}
	// None of these reads another's result, so they run beside the overlay
	// read rather than after it.
	var shadowed bool
	var group sync.WaitGroup
	group.Go(func() { shadowed = nativeShadowAvailable(ctx, deps, aos) })
	group.Go(func() { request.ShadowID = mintShadowID(ctx, deps, aos) })
	group.Go(func() {
		request.Workspace = workspaceLabel(ctx, deps, cwd, cmd.IsSet("working-directory"))
	})
	if creatureWanted(cmd.Bool("no-creature")) && !request.Headless {
		group.Go(func() {
			request.Creature = bakeCreaturePlate(role, creaturePresence, creatureWholeWindow)
		})
	}
	document, err := loadOverlay(ctx, deps, agentCompose, role, seat, request.Expression, "")
	group.Wait()
	if err != nil {
		return err
	}
	if reuse := strings.TrimSpace(cmd.String("shadow-id")); reuse != "" {
		if !shadowSessionID.MatchString(reuse) {
			return withExit(exitUsage, fmt.Errorf("--shadow-id %q is not a shadow code", reuse))
		}
		request.ShadowID = reuse
	}
	// Two seats of a role differ by an adjective, so a stamp says which sent it. An
	// agent-compose too old to honor the name falls back to a slot.
	var held func(string) (time.Time, bool)
	if deps.ledger != nil {
		held = resumableHeld(deps.ledger)
	}
	chosen, err := chooseIdentity(identityPoolOf(roster, role), role, cmd.String("identity"), cmd.String("prefer-identity"), deps.claim, held)
	if err != nil {
		return err
	}
	if chosen != "" && chosen != document.Seat.Name {
		renamed, err := loadOverlay(ctx, deps, agentCompose, role, seat, request.Expression, chosen)
		if err != nil {
			return err
		}
		if renamed.Seat.Name == chosen {
			document, request.Identity = renamed, chosen
		}
	}
	// The identity's name is only known once the overlay is read, and the name
	// has to be settled before it reaches the harness's argv.
	if base := sessionName(document.Seat.Name, role, ""); base != "" && deps.claim != nil {
		request.Instance = poolSlot(base, deps.claim(base, cmd.Bool("dry-run")))
	}
	plan, err := buildLaunchPlan(document, request, cwd, self, agentCompose, aos, shadowed)
	if err != nil {
		return err
	}
	if cmd.Bool("dry-run") {
		if !cmd.Bool("json") {
			return renderPlan(stdout, document, plan)
		}
		encoded, err := json.MarshalIndent(plan, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal the launch plan: %w", err)
		}
		_, err = fmt.Fprintf(stdout, "%s\n", encoded)
		return err
	}
	// A headless session has no window to open, so the session stage itself
	// runs detached and hands the harness to the daemon. See docs/aterm-daemon.md.
	if request.Headless {
		if err := deps.headless(ctx, self, plan.Session[1:]...); err != nil {
			return withExit(exitSpawn, fmt.Errorf("start the headless session: %w", err))
		}
		return announce(stdout, plan)
	}
	terminal, err := requireTerminal(deps.lookPath, request.TerminalBin)
	if err != nil {
		return fmt.Errorf("terminal binary: %w", err)
	}
	if installed := bundleTerminal(request.Role); installed != "" {
		terminal = installed
	}
	if err := deps.spawn(ctx, terminal, plan.Arguments...); err != nil {
		return withExit(exitSpawn, fmt.Errorf("open the window: %w", err))
	}
	return announce(stdout, plan)
}

func announce(writer io.Writer, plan launchPlan) error {
	_, err := fmt.Fprintf(writer, "%s // %s\n", plan.Identity.Annotation, plan.Identity.Seat)
	return err
}

// resolveInvocation turns the positional tail into a validated role and seat.
// A bare invocation asks, since the roster is what the caller usually lacks.
func resolveInvocation(
	ctx context.Context,
	deps commandDeps,
	aosBin string,
	document rosterDocument,
	args []string,
) (string, string, []string, error) {
	args = append([]string(nil), args...)
	role := ""
	seat := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		role = strings.TrimSpace(args[0])
		args = args[1:]
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			seat = strings.TrimSpace(args[0])
			args = args[1:]
		}
	}
	if role == "" {
		if !deps.tty() {
			return "", "", nil, withExit(exitUsage, fmt.Errorf(
				"a role is required when treehouse is not attached to a terminal. `treectl --list` names them",
			))
		}
		picked, pickedSeat, err := deps.pick(document)
		if err != nil {
			return "", "", nil, err
		}
		return picked, pickedSeat, args, nil
	}
	if !safeRoleSlug(role) {
		return "", "", nil, withExit(exitUsage, fmt.Errorf("role %q is not a safe role slug", role))
	}
	selected, ok := document.role(role)
	if !ok {
		return "", "", nil, unknownRoleError(role, document)
	}
	native := selected.nativeSeats()
	if len(native) == 0 {
		return "", "", nil, withExit(exitOffRoster, fmt.Errorf("role %s has no launchable native seat", role))
	}
	if deps.authorize != nil {
		if err := deps.authorize(role); err != nil {
			return "", "", nil, err
		}
	}
	if seat == "" {
		picked, err := defaultSeat(ctx, deps, aosBin, selected)
		if err != nil {
			return "", "", nil, err
		}
		return role, picked, args, nil
	}
	if !isNativeHarness(seat) || !seatInRole(seat, selected) {
		return "", "", nil, unknownSeatError(seat, selected)
	}
	return role, seat, args, nil
}

// defaultSeat asks aos, which owns the launch profiles, so this binary carries no
// second parser of them. Its cross-role refusal is the one answer not fallen back on.
func defaultSeat(ctx context.Context, deps commandDeps, aosBin string, role rosterRole) (string, error) {
	if aos, err := requireBinary(deps.lookPath, aosBin); err == nil {
		command := []string{aos, "_launch-agent", role.Slug}
		raw, err := whileWaiting2(deps.notice, command, func() ([]byte, error) {
			return deps.output(ctx, command[0], command[1:]...)
		})
		if err == nil {
			seat := strings.TrimSpace(string(raw))
			if isNativeHarness(seat) && seatInRole(seat, role) {
				return seat, nil
			}
		} else if exitCodeFor(err) == exitCrossRole {
			return "", err
		}
	}
	// An aos too old for the verb still launches, on roles.json's own order
	// whose first native entry is the frontier seat.
	return role.nativeSeats()[0].Harness, nil
}

// validateWindow refuses a bad window option here, where the message can name
// the flag, rather than letting kitty refuse an argv it did not ask for.
func validateWindow(startAs, fontSize string) error {
	states := []string{"normal", "maximized", "fullscreen", "minimized"}
	if !slices.Contains(states, strings.TrimSpace(startAs)) {
		return withExit(exitUsage, fmt.Errorf(
			"--start-as %q is not one of %s", startAs, strings.Join(states, ", ")))
	}
	size, err := strconv.ParseFloat(strings.TrimSpace(fontSize), 64)
	if err != nil || size <= 0 {
		return withExit(exitUsage, fmt.Errorf("--font-size %q is not a positive number", fontSize))
	}
	return nil
}

// requireTerminal falls back to the default terminal when an inherited
// ATERM_TERMINAL_BIN is gone, since a prune can delete the launching bundle.
func requireTerminal(lookPath func(string) (string, error), name string) (string, error) {
	resolved, err := requireBinary(lookPath, name)
	if err == nil || strings.TrimSpace(name) != os.Getenv(terminalBinEnv) || name == defaultTerminalBin {
		return resolved, err
	}
	if fallback, fallbackErr := requireBinary(lookPath, defaultTerminalBin); fallbackErr == nil {
		return fallback, nil
	}
	return "", err
}

func requireBinary(lookPath func(string) (string, error), name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", withExit(exitUsage, fmt.Errorf("binary name is empty"))
	}
	resolved, err := lookPath(name)
	if err != nil {
		return "", withExit(exitMissing, fmt.Errorf("%q was not found on PATH: %w", name, err))
	}
	return resolved, nil
}

func validateWorkingDirectory(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("working directory is empty")
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %w", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", fmt.Errorf("inspect working directory %q: %w", absolute, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("working directory %q is not a directory", absolute)
	}
	return absolute, nil
}
