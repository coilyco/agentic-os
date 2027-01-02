package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"text/template"

	"github.com/urfave/cli/v3"
)

// launchdLabel is the agent that runs the daemon at login and brings it back
// after a crash. See docs/aterm-daemon.md.
const launchdLabel = "dev.coilyco.aterm-daemon"

//go:embed launchd.plist.tmpl
var launchdTemplate string

// launchdOptions is what the plist varies on. Extra is a test's way to point
// the job at its own socket without touching the real daemon's.
type launchdOptions struct {
	Label string
	Bin   string
	Home  string
	Extra []string
}

const launchdSystemPath = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"

// daemonLoginPath puts the login shell's PATH in front, as a bundle launcher does, so the
// daemon finds tools wherever the user keeps them. See bundleLauncher.
const daemonLoginPath = `live=$(/bin/zsh -lc 'printf %s "$PATH"' 2>/dev/null) || live=''; ` +
	`if [ -n "$live" ]; then PATH="$live:$PATH"; fi; export PATH`

// daemonEnvLoader reads daemon.env as a launcher does: literal KEY=VALUE text,
// ATERM_ keys only, never sourced. See docs/aterm-bundles.md.
const daemonEnvLoader = `f="${XDG_CONFIG_HOME:-$HOME/.config}/aterm/daemon.env"; ` +
	`if [ -f "$f" ]; then while IFS= read -r line || [ -n "$line" ]; do ` +
	`case "$line" in ATERM_*=*) k="${line%%=*}"; case "$k" in *[!A-Za-z0-9_]*) ;; *) export "$k=${line#*=}";; esac;; esac; ` +
	`done < "$f"; fi`

// renderLaunchdPlist is the agent's plist for one user. The job sources the
// host's daemon.env itself, since no app launcher exports it for a launchd job.
func renderLaunchdPlist(options launchdOptions) (string, error) {
	if options.Label == "" {
		options.Label = launchdLabel
	}
	if options.Bin == "" || options.Home == "" {
		return "", errors.New("the plist needs the treehouse binary and the home directory")
	}
	command := shellQuote(options.Bin) + " daemon --idle 0"
	for _, arg := range options.Extra {
		command += " " + shellQuote(arg)
	}
	script := daemonEnvLoader + "; " + daemonLoginPath + "; exec " + command
	// The static PATH is the fallback when the login shell prints none. A web launch runs on
	// the daemon's PATH, and claude installs only under ~/.local/bin.
	path := filepath.Join(options.Home, ".local", "bin") + ":" + launchdSystemPath
	fields := map[string]string{
		"Label":  xmlEscape(options.Label),
		"Path":   xmlEscape(path),
		"Script": xmlEscape(script),
		"Log":    xmlEscape(filepath.Join(options.Home, "Library", "Logs", "aterm-daemon.log")),
	}
	parsed, err := template.New("plist").Option("missingkey=error").Parse(launchdTemplate)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := parsed.Execute(&out, fields); err != nil {
		return "", err
	}
	return out.String(), nil
}

// launchctl runs the macOS service manager. A variable so a test can watch the
// calls without touching the host's.
var launchctl = func(args ...string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("launchd is macOS only")
	}
	return exec.Command("launchctl", args...).Run()
}

func launchdTarget() string {
	return "gui/" + strconv.Itoa(os.Getuid()) + "/" + launchdLabel
}

// launchdLoaded is whether the agent is loaded in this user's login domain.
func launchdLoaded() bool { return launchctl("print", launchdTarget()) == nil }

// launchdGOOS is a variable so a test can walk the macOS paths on any host.
var launchdGOOS = runtime.GOOS

// launchdPlistPath reads the account's home, since a session may stage $HOME elsewhere.
var launchdPlistPath = func() (string, error) {
	account, err := user.Current()
	if err != nil {
		return "", err
	}
	return filepath.Join(account.HomeDir, "Library", "LaunchAgents", launchdLabel+".plist"), nil
}

// launchdServes is whether the agent owns the daemon on this socket.
func launchdServes(socket string) bool {
	return launchdGOOS == "darwin" && socket == defaultDaemonSocket()
}

// startViaLaunchd loads and starts the agent's daemon. handled is false where launchd has
// no say. A detached fallback would cost every seat its DNS and clipboard (COI-4103).
func startViaLaunchd(socket string) (handled bool, err error) {
	if !launchdServes(socket) {
		return false, nil
	}
	if !launchdLoaded() {
		plist, err := launchdPlistPath()
		if err != nil {
			return true, fmt.Errorf("find the launchd agent %s: %w", launchdLabel, err)
		}
		domain := "gui/" + strconv.Itoa(os.Getuid())
		if err := launchctl("bootstrap", domain, plist); err != nil {
			return true, fmt.Errorf("the launchd agent %s is not loaded and could not be loaded (%w). "+
				"Install it with `treectl daemon launchd > %s && launchctl bootstrap %s %s`",
				launchdLabel, err, shellQuote(plist), domain, shellQuote(plist))
		}
	}
	if err := launchctl("kickstart", launchdTarget()); err != nil {
		return true, fmt.Errorf("the launchd agent %s did not start the daemon: %w", launchdLabel, err)
	}
	return true, nil
}

// stableBinary is the path for a plist. An upgrade removes the Cellar path
// os.Executable reports, so prefer the PATH entry resolving to the same file.
func stableBinary() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	// treectl first, so a plist never names a name the formula no longer links.
	for _, name := range []string{commandName, filepath.Base(self)} {
		if onPath, err := exec.LookPath(name); err == nil {
			a, errA := filepath.EvalSymlinks(onPath)
			b, errB := filepath.EvalSymlinks(self)
			if errA == nil && errB == nil && a == b {
				return onPath, nil
			}
		}
	}
	return self, nil
}

func newDaemonLaunchdCommand() *cli.Command {
	return &cli.Command{
		Name:  "launchd",
		Usage: "print the launchd agent that runs the daemon at login and revives it after a crash",
		Description: "Write it to ~/Library/LaunchAgents/" + launchdLabel + ".plist and load it with\n" +
			"launchctl bootstrap. Host rollout belongs to ansible, which stops any daemon already\n" +
			"running first, since a daemon from before session holders ends every session when it stops.",
		Flags: []cli.Flag{&cli.StringFlag{Name: "bin", Usage: "treehouse binary the job runs, default the one on PATH"}},
		Action: func(_ context.Context, cmd *cli.Command) error {
			bin := cmd.String("bin")
			if bin == "" {
				var err error
				if bin, err = stableBinary(); err != nil {
					return err
				}
			}
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			plist, err := renderLaunchdPlist(launchdOptions{Bin: bin, Home: home})
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(cmd.Root().Writer, plist)
			return err
		},
	}
}
