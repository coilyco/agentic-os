package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/urfave/cli/v3"
)

// passkeyCheckFeature is a daemon that answers passkey_check. docs: references/passkey.md
const passkeyCheckFeature = "passkey-check"

// The states a check line takes. A finding is about this caller, never Kai's
// terminal, so it alone does not fail the run.
const (
	checkPass    = "pass"
	checkFail    = "fail"
	checkUnknown = "unknown"
	checkFinding = "finding"
)

// passkeyCheck is one line of `treehouse passkey check`.
type passkeyCheck struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

var gatePassDetail = map[string]string{
	"caller":  "this caller is a terminal, not a browser",
	"primary": "this daemon holds its own passkeys, so it may mint",
	"session": "this caller is outside every session, which a server requires",
}

func gateResult(name string, err error, finding func(error) bool) passkeyCheck {
	switch {
	case err == nil:
		return passkeyCheck{Name: name, State: checkPass, Detail: gatePassDetail[name]}
	case finding(err):
		return passkeyCheck{Name: name, State: checkFinding, Detail: err.Error() + ". That refusal is about this caller, and Kai's own terminal is not refused for it"}
	}
	return passkeyCheck{Name: name, State: checkFail, Detail: err.Error()}
}

func publishResult(detail string, err error) passkeyCheck {
	if err != nil {
		return passkeyCheck{Name: "publish", State: checkFail, Detail: err.Error()}
	}
	return passkeyCheck{Name: "publish", State: checkPass, Detail: detail}
}

// awsCLI is the aws a publish runs, shared by the put and the check.
func awsCLI() (string, error) {
	aws, err := exec.LookPath("aws")
	if err != nil {
		return "", errors.New("aws is not on PATH here, so run `treehouse passkey publish` where it is")
	}
	return aws, nil
}

// publishReady is what a publish to name needs before its put. A test swaps it.
var publishReady = func(name string) (string, error) {
	if name == "off" {
		return "publishing is off, so enroll prints the code and returns", nil
	}
	aws, err := awsCLI()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// The identity stays unprinted, since it carries the account number.
	command := exec.CommandContext(ctx, aws, "sts", "get-caller-identity", "--region", "us-east-1")
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = io.Discard, &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("aws resolves no credentials here, so the publish to %s would fail: %s", name, stderrOr(stderr.String(), err))
	}
	return fmt.Sprintf("aws resolves credentials, so the publish to %s will be tried. Only the put proves they may write it", name), nil
}

func stderrOr(text string, fallback error) string {
	if line := firstLine(text); line != "" {
		return line
	}
	return fallback.Error()
}

func newPasskeyCheckCommand() *cli.Command {
	return &cli.Command{
		Name:  "check",
		Usage: "check each step `passkey enroll` takes against a daemon, minting no code and prompting for nothing",
		Description: "Asks the daemon for the gates passkey_mint meets, from the same list, and reports each\n" +
			"as pass, fail, unknown or finding. A finding is a refusal of this caller that Kai's own\n" +
			"terminal would not meet, such as a browser. Exits nonzero when any other line would stop\n" +
			"a real enroll.",
		Flags: []cli.Flag{
			passkeysSSMFlag(),
			&cli.BoolFlag{Name: "no-publish", Usage: "check an enroll that would not publish"},
			&cli.StringFlag{Name: "host", Usage: "a tailnet host whose daemon to check, as name or name:port. Empty checks the daemon an enroll here reaches"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			plan := publishPlan{name: cmd.String("passkeys-ssm"), named: cmd.IsSet("passkeys-ssm"), off: cmd.Bool("no-publish")}
			return runPasskeyCheck(cmd.Root().Writer, cmd.String("host"), plan)
		},
	}
}

// publishPlan is what the enroll flags say about publishing, resolved as publishTarget
// resolves it for a real enroll.
type publishPlan struct {
	name       string
	named, off bool
}

func (p publishPlan) target() string {
	if p.off || p.name == "off" {
		return ""
	}
	return p.name
}

// offDetail says why nothing would be published, naming the default when no flag did.
func (p publishPlan) offDetail() string {
	if !p.named && !p.off {
		return "off (default): nothing is published unless --passkeys-ssm names a parameter"
	}
	return "off: --no-publish or --passkeys-ssm off"
}

func runPasskeyCheck(out io.Writer, host string, plan publishPlan) error {
	target := "the daemon an enroll here reaches"
	if host != "" {
		target = host + " over the tailnet"
	}
	fmt.Fprintf(out, "treehouse passkey check: %s, %s, this treehouse %s. No code is minted and nothing prompts.\n", target, time.Now().UTC().Format(time.RFC3339), version)
	checks, err := passkeyChecks(host, plan)
	for _, check := range checks {
		fmt.Fprintf(out, "%-8s %-9s %s\n", strings.ToUpper(check.State), check.Name, check.Detail)
	}
	if err != nil {
		return err
	}
	stopping := 0
	for _, check := range checks {
		if check.State == checkFail || check.State == checkUnknown {
			stopping++
		}
	}
	if stopping > 0 {
		return withExit(exitFailure, fmt.Errorf("%d check(s) would stop or could not clear `treehouse passkey enroll`", stopping))
	}
	return nil
}

// passkeyChecks returns the lines in the order an enroll meets them. An error means
// the daemon was never reached, and its line is already in the list.
func passkeyChecks(host string, plan publishPlan) ([]passkeyCheck, error) {
	var c *conn
	var via string
	var err error
	if host == "" {
		c, err = dialDaemon(false)
		via = "on " + daemonSocket()
	} else {
		c, via, err = dialTailnetDaemon(host)
	}
	if err != nil {
		return []passkeyCheck{{Name: "reachable", State: checkFail, Detail: err.Error()}}, withExit(exitMissing, errors.New("the daemon was not reached, so nothing past that was checked"))
	}
	defer c.Close()
	checks := []passkeyCheck{{Name: "reachable", State: checkPass, Detail: "the daemon answered " + via}, versionCheck(c.peerVersion)}
	if err := requirePasskeyFeature(c.features); err != nil {
		return append(checks, passkeyCheck{Name: "passkey", State: checkFail, Detail: err.Error()}), nil
	}
	name := plan.target()
	if !slices.Contains(c.features, passkeyCheckFeature) {
		why := fmt.Sprintf("the daemon's build %s predates passkey_check, so its gates cannot be asked without minting", c.peerVersion)
		checks = append(checks, passkeyCheck{Name: "gates", State: checkUnknown, Detail: why})
		if host != "" && name != "" {
			return append(checks, passkeyCheck{Name: "publish", State: checkUnknown, Detail: why}), nil
		}
	} else {
		message := frame{Type: "passkey_check"}
		if host != "" {
			// Over the tailnet, the daemon's side is where an enroll there would publish from.
			message.PasskeysSSM = name
		}
		reply, err := c.request(message)
		if err != nil {
			return append(checks, passkeyCheck{Name: "gates", State: checkFail, Detail: err.Error()}), nil
		}
		checks = append(checks, reply.PasskeyChecks...)
		if host != "" && name != "" {
			return checks, nil
		}
	}
	if name == "" {
		return append(checks, passkeyCheck{Name: "publish", State: checkPass, Detail: plan.offDetail()}), nil
	}
	detail, err := publishReady(name)
	return append(checks, publishResult(detail, err)), nil
}

func versionCheck(daemon string) passkeyCheck {
	if daemon == version {
		return passkeyCheck{Name: "version", State: checkPass, Detail: "the daemon and this treehouse are both " + version}
	}
	return passkeyCheck{Name: "version", State: checkFinding, Detail: fmt.Sprintf("the daemon is %s and this treehouse is %s. Enroll needs only the passkey feature, so skew alone stops nothing", daemon, version)}
}

func requirePasskeyFeature(features []string) error {
	if !slices.Contains(features, passkeyFeature) {
		return errors.New("the running treehouse daemon predates passkeys. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	return nil
}

// passkeyCheckTimeout bounds the whole tailnet exchange, a daemon-side aws call included.
const passkeyCheckTimeout = 45 * time.Second

// dialTailnetDaemon opens the websocket a sibling daemon's page would, read-only as
// every remote device starts. target is a peer's short or full name, with :port.
func dialTailnetDaemon(target string) (*conn, string, error) {
	name, port, hasPort := strings.Cut(target, ":")
	if !hasPort {
		port = tailnetPortFor(name, os.Getenv(daemonPeerPortsEnv))
	}
	self, peers, err := readTailnetPeers()
	if err != nil {
		return nil, "", fmt.Errorf("this host cannot read its tailnet, so it cannot reach %s: %w", name, err)
	}
	fqdn := ""
	for _, peer := range peers {
		if strings.EqualFold(peer.FQDN, name) || strings.EqualFold(shortName(peer.FQDN), name) {
			fqdn = peer.FQDN
		}
	}
	if fqdn == "" {
		return nil, "", fmt.Errorf("no online tailnet peer is named %s. From here a pod still starting and a daemon down look alike, "+
			"since its tailnet node is absent either way. On that host, `treehouse passkey check` without --host tells them apart", name)
	}
	selfPort, set := os.LookupEnv(daemonTailnetPortEnv)
	if !set || selfPort == "" {
		selfPort = defaultTailnetPort
	}
	ctx, cancel := context.WithTimeout(context.Background(), passkeyCheckTimeout)
	authority := net.JoinHostPort(fqdn, port)
	ws, response, err := websocket.Dial(ctx, "wss://"+authority+"/", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"https://" + net.JoinHostPort(self, selfPort)}},
	})
	if err != nil {
		cancel()
		if response != nil {
			return nil, "", fmt.Errorf("%s is on the tailnet and answered %d, so its listener is up and refused this host", shortName(fqdn), response.StatusCode)
		}
		return nil, "", fmt.Errorf("%s is on the tailnet but its daemon is not serving on port %s. A daemon still starting and one down look alike from here: %w", shortName(fqdn), port, err)
	}
	ws.SetReadLimit(maxFrame)
	c := newWebsocketConn(ctx, ws)
	closer := c.closer
	c.closer = func() error { defer cancel(); return closer() }
	if err := c.greet(); err != nil {
		_ = c.Close()
		return nil, "", err
	}
	return c, "at " + shortName(fqdn) + " port " + port, nil
}

// tailnetPortFor reads a peer's port from ATERM_DAEMON_PEER_PORTS, as the daemon's
// discovery does, else the default.
func tailnetPortFor(name, entries string) string {
	if entries != "" {
		if ports, err := parsePeerPorts(strings.Split(entries, ",")); err == nil {
			if port, ok := ports[strings.ToLower(name)]; ok {
				return port
			}
		}
	}
	return defaultTailnetPort
}
