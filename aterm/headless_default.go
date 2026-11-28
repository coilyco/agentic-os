package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"
)

// headlessEnv makes every launch headless unless it says otherwise. It is an operator's
// preference, unset by default, read from the environment or daemon.env (COI-3901).
const headlessEnv = "ATERM_HEADLESS"

// headlessConfig is the daemon.env read, a variable so the tests never see the host's.
var headlessConfig = func() (string, bool) { return daemonEnvValue(headlessEnv) }

// headlessDefault is ATERM_HEADLESS from the environment, else its line in daemon.env,
// which a launch from a seat's shell does not otherwise see. Unset or unparsed is false.
func headlessDefault() bool {
	value, ok := os.LookupEnv(headlessEnv)
	if !ok {
		value, ok = headlessConfig()
	}
	if !ok {
		return false
	}
	on, err := strconv.ParseBool(strings.TrimSpace(value))
	return err == nil && on
}

// headlessFor is the --headless a command was given, else the operator default.
func headlessFor(cmd *cli.Command) bool {
	if cmd.IsSet("headless") {
		return cmd.Bool("headless")
	}
	return headlessDefault()
}

// daemonEnvValue reads one key from daemon.env as the shell loaders do: literal
// KEY=VALUE lines, the last one winning, nothing sourced.
func daemonEnvValue(key string) (string, bool) {
	config := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		config = filepath.Join(home, ".config")
	}
	file, err := os.Open(filepath.Join(config, "aterm", "daemon.env"))
	if err != nil {
		return "", false
	}
	defer file.Close()
	value, found := "", false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if k, v, ok := strings.Cut(scanner.Text(), "="); ok && k == key {
			value, found = v, true
		}
	}
	return value, found
}
