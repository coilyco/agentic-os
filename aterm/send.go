package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

const agentsFormat = "aterm.agents.v1"

func newDaemonCommand() *cli.Command {
	var command *cli.Command
	hostIdentity := func(name string) cli.ValueSourceChain {
		return cli.NewValueSourceChain(hostIdentityEnv{name: name, socket: func() string { return command.String("socket") }})
	}
	command = &cli.Command{
		Name:  "daemon",
		Usage: "run the host daemon that routes every session, in the foreground",
		Description: "A session starts the daemon on its own, so this verb is for a service\n" +
			"manager or for watching one. It exits after five idle minutes, or never with --idle 0.",
		Commands: []*cli.Command{newDaemonLaunchdCommand()},
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "socket", Value: daemonSocket(), Usage: "unix socket to serve"},
			&cli.StringFlag{
				Name:    "websocket",
				Value:   defaultDaemonWS,
				Usage:   "loopback address for browser clients, empty for none",
				Sources: cli.EnvVars(daemonWSEnv),
			},
			&cli.StringFlag{
				Name:    "tailnet-port",
				Value:   defaultTailnetPort,
				Usage:   "HTTPS port on this node's tailnet address, empty for none",
				Sources: cli.EnvVars(daemonTailnetPortEnv),
			},
			&cli.StringFlag{
				Name:    "tailnet-cert-dir",
				Usage:   "directory holding a root-fetched tls.crt and tls.key, so the listener never runs tailscale cert and needs no tailscaled operator grant",
				Sources: cli.EnvVars(daemonTailnetCertDirEnv),
			},
			&cli.StringSliceFlag{
				Name:    "peer-port",
				Usage:   "name=port of a peer whose daemon is not on --tailnet-port, so host discovery dials it there",
				Sources: cli.EnvVars(daemonPeerPortsEnv),
			},
			&cli.StringSliceFlag{
				Name:    "allow-tags",
				Value:   defaultAllowTags,
				Usage:   "tailnet tags whose devices may attach, besides this node owner's own",
				Sources: cli.EnvVars(daemonAllowTagsEnv),
			},
			&cli.StringSliceFlag{
				Name:    "canonical-pin-roles",
				Usage:   "roles whose one canonical seat this host keeps pinned, so the pin follows a relaunch",
				Sources: cli.EnvVars(daemonCanonicalPinRolesEnv),
			},
			&cli.BoolFlag{
				Name:    "pin-anchor",
				Usage:   "this host is where the person sits: while they type here it holds the one canonical pin and every other host holds none",
				Sources: cli.EnvVars(daemonPinAnchorEnv),
			},
			&cli.StringSliceFlag{
				Name:    "allow-owners",
				Usage:   "tailnet logins whose untagged devices may attach, since a tagged node has no owner of its own",
				Sources: cli.EnvVars(daemonAllowOwnersEnv),
			},
			&cli.StringFlag{
				Name:    "mesh",
				Value:   "on",
				Usage:   "links to other hosts' daemons, so seats send across hosts. off neither dials nor accepts one",
				Sources: hostIdentity(daemonMeshEnv),
			},
			&cli.StringSliceFlag{
				Name:    "mesh-peers",
				Usage:   "tailnet names or tag:x of peers to link with besides those allowed to attach, such as a tagged service node",
				Sources: hostIdentity(daemonMeshPeersEnv),
			},
			&cli.StringSliceFlag{
				Name:    "allow-origins",
				Value:   defaultAllowOrigins,
				Usage:   "hosted client pages that may open a session socket on the tailnet",
				Sources: cli.EnvVars(daemonAllowOrigins),
			},
			&cli.StringSliceFlag{
				Name:    "passkey-app-origins",
				Usage:   "android:apk-key-hash: origins of installed apps that may assert the passkey, from the app's signing key",
				Sources: cli.EnvVars(daemonPasskeyAppOrigins),
			},
			&cli.StringFlag{
				Name:    "passkeys-from",
				Usage:   "follow the passkeys another daemon publishes in this file, read-only, so one enrollment unlocks both",
				Sources: cli.EnvVars("ATERM_PASSKEYS_FROM"),
			},
			&cli.StringFlag{Name: "client-dir", Value: defaultClientDir(), Usage: "built treehouse client served at /"},
			&cli.DurationFlag{Name: "idle", Value: daemonIdle, Usage: "exit after this long with no session and no client, 0 for never"},
			&cli.StringFlag{
				Name:    "seat-user",
				Usage:   "uid:gid to run seats as, so a seat cannot read the daemon's files. Linux only, the daemon must be root",
				Sources: cli.EnvVars("ATERM_SEAT_USER"),
			},
			&cli.StringFlag{
				Name:    "seat-proof",
				Usage:   "one command to run as the seat user at start, its output logged, to show what a seat sees",
				Sources: cli.EnvVars("ATERM_SEAT_PROOF"),
			},
			&cli.BoolFlag{Name: "end-sessions", Usage: "end every session when the daemon stops, instead of leaving them for the next daemon"},
			&cli.StringFlag{
				Name:    "sentry-dsn",
				Usage:   "Sentry DSN for the cron check-in each interval and for panic capture, empty for none",
				Sources: cli.EnvVars(sentryDSNEnv),
			},
			&cli.StringFlag{
				Name:    "vapid-key",
				Usage:   "VAPID private key that turns on Web Push to a closed browser, empty for none",
				Sources: cli.EnvVars(vapidKeyEnv),
			},
			&cli.StringFlag{
				Name:    "placement",
				Usage:   "weight from 0 to 100 for a seat started with no host, 0 for never. Empty gives 0 on an ephemeral host and 1 elsewhere",
				Sources: cli.EnvVars(daemonPlacementEnv),
			},
			&cli.BoolFlag{
				Name:    "approve-enrollments",
				Usage:   "on a personal host holding a key, an enrolled device approves a new one instead of Touch ID",
				Sources: cli.EnvVars("ATERM_APPROVE_ENROLLMENTS"),
			},
			&cli.StringSliceFlag{
				Name:    "treehouse-remote-seats",
				Usage:   "seats a remote MCP client may drive through the Treehouse broker, comma separated, none by default. Open only a scratch seat that holds no credentials",
				Sources: cli.EnvVars("ATERM_TREEHOUSE_REMOTE_SEATS"),
			},
			&cli.StringFlag{
				Name:    "treehouse-broker",
				Usage:   "wss address of the Treehouse broker this daemon dials, empty for none. Needs --treehouse-accounts and --treehouse-dir",
				Sources: hostIdentity("ATERM_TREEHOUSE_BROKER"),
			},
			&cli.StringFlag{
				Name:    "treehouse-accounts",
				Usage:   "https address of Treehouse accounts, whose signed tokens this daemon trusts",
				Sources: cli.EnvVars("ATERM_TREEHOUSE_ACCOUNTS"),
			},
			&cli.StringFlag{
				Name:    "treehouse-dir",
				Usage:   "directory holding daemon.key (mode 0600) and daemon.cert, the daemon's Treehouse identity",
				Sources: hostIdentity("ATERM_TREEHOUSE_DIR"),
			},
			&cli.StringFlag{
				Name:    "treehouse-pages",
				Usage:   "https address of the Treehouse pages API that seats publish pages to, empty for none. Needs the three flags above",
				Sources: cli.EnvVars("ATERM_TREEHOUSE_PAGES"),
			},
			&cli.StringFlag{
				Name:    "treehouse-page-link",
				Usage:   "https address of the client that opens a page, which a seat gets back with p/<id> added, empty for none",
				Sources: cli.EnvVars("ATERM_TREEHOUSE_PAGE_LINK"),
			},
			&cli.StringFlag{
				Name:    "treehouse-provision-secret-file",
				Usage:   "file holding the secret that lets this daemon claim its Treehouse certificate with no code typed, for a target Treehouse starts itself. Needs the three flags above",
				Sources: hostIdentity("ATERM_TREEHOUSE_PROVISION_SECRET_FILE"),
			},
			&cli.StringFlag{
				Name:    "treehouse-name",
				Usage:   "this daemon's name in the client when it claims a certificate, the host name when empty",
				Sources: cli.EnvVars("ATERM_TREEHOUSE_NAME"),
			},
			&cli.StringFlag{
				Name:    "treehouse-substrate",
				Value:   "other",
				Usage:   "mac, microvm, gke or other, sent when this daemon claims a certificate",
				Sources: cli.EnvVars("ATERM_TREEHOUSE_SUBSTRATE"),
			},
			&cli.StringFlag{
				Name:    "treehouse-config-dir",
				Usage:   "directory holding the Treehouse configuration snapshot, else AGENT_COMPOSE_CONFIG_DIR, else ~/.agent-compose/config. off reads none",
				Sources: cli.EnvVars("ATERM_TREEHOUSE_CONFIG_DIR"),
			},
			&cli.StringFlag{
				Name:    "links-config",
				Usage:   "file naming the connector that resolves refs in a transcript, else ~/.config/aterm/links.json. off reads none",
				Sources: cli.EnvVars(linkConfigEnv),
			},
			&cli.StringFlag{
				Name:    "linear-config",
				Usage:   "file naming the connector for Linear records, else ~/.config/aterm/linear.json. off reads none",
				Sources: cli.EnvVars(linearConfigEnv),
			},
			&cli.StringFlag{
				Name:    "discord-config",
				Usage:   "file naming the connector that lists Discord channels, else ~/.config/aterm/discord.json. off reads none",
				Sources: cli.EnvVars(discordConfigEnv),
			},
			&cli.BoolFlag{
				Name:    "link-previews",
				Value:   true,
				Usage:   "read a card for a web address in a message the operator sent. false fetches nothing",
				Sources: cli.EnvVars(linkPreviewsEnv),
			},
			&cli.StringSliceFlag{
				Name:    "link-preview-skip",
				Usage:   "domain never fetched for a preview, its subdomains too",
				Sources: cli.EnvVars(linkPreviewSkipEnv),
			},
			&cli.BoolFlag{
				Name:    "widget-urls",
				Value:   true,
				Usage:   "fetch url widgets from public https addresses. false fetches nothing",
				Sources: cli.EnvVars(widgetURLsEnv),
			},
			&cli.BoolFlag{
				Name:    "claude-usage",
				Value:   true,
				Usage:   "read this host's Claude plan usage every 10 minutes with one request to Anthropic, and keep it as a tile. false reads nothing",
				Sources: cli.EnvVars(claudeUsageEnv),
			},
			&cli.StringFlag{
				Name:    "widget-mcp-config",
				Usage:   "mcporter.json that mcp widgets read, else ~/.mcporter/mcporter.json. off reads none",
				Sources: cli.EnvVars(widgetInventoryEnv),
			},
			&cli.StringFlag{
				Name:    "resume-window",
				Value:   resumeUntilCloseWord,
				Usage:   "how long a remote device's unlock survives a dropped connection, so a phone lock costs no new fingerprint. app lasts until the client app closes, 0 keeps an unlock on one connection, or give a duration",
				Sources: cli.EnvVars(resumeWindowEnv),
			},
			&cli.StringFlag{
				Name:    "idle-lock",
				Value:   idleLockDefault,
				Usage:   "how long a remote device stays unlocked with no action from its person, then it is locked and shown nothing. 0 or off never ends it",
				Sources: cli.EnvVars(idleLockEnv),
			},
			&cli.BoolFlag{
				Name:    "loopback-unlock",
				Usage:   "a browser on this host unlocks with a passkey or device key before it types, as a remote device does",
				Sources: cli.EnvVars(loopbackUnlockEnv),
			},
			&cli.IntFlag{
				Name:    "seat-limit",
				Usage:   "the most live seats this host runs, 0 for no limit. Plain terminals do not count",
				Sources: cli.EnvVars(seatLimitEnv),
			},
			&cli.StringFlag{
				Name:    "node",
				Usage:   "which machine this daemon is on, the kernel's boot id when unset. Daemons given one value show as one host",
				Sources: cli.EnvVars(nodeEnv),
			},
			&cli.StringSliceFlag{
				Name:    "seat-roles",
				Usage:   "the only roles this host runs seats of, any role when unset",
				Sources: cli.EnvVars(seatRolesEnv),
			},
			&cli.StringSliceFlag{
				Name:    "host-aliases",
				Usage:   "alias=host pairs, so `seat@alias` reaches a daemon host by another name. None when unset",
				Sources: cli.EnvVars(hostAliasesEnv),
			},
			&cli.StringSliceFlag{
				Name:    "keep-seats",
				Usage:   "roles this host keeps one live seat of, opening a headless one whenever a role has none. None when unset",
				Sources: cli.EnvVars(keepSeatsEnv),
			},
			&cli.StringSliceFlag{
				Name:    "seat-env",
				Usage:   "variables a new seat takes from this daemon when the shell that launched it lacks them, such as a credential only this host holds. Plain terminals get none",
				Sources: cli.EnvVars(seatEnvNamesEnv),
			},
			&cli.StringFlag{
				Name:    "guard-shims",
				Usage:   "directory of guarded replacement binaries that every seat's PATH leads with, so the guard binds a seat and no other process. Plain terminals get none",
				Sources: cli.EnvVars(guardShimsEnv),
			},
			&cli.IntFlag{
				Name:    "session-warn-gb",
				Value:   defaultSessionWarn,
				Usage:   "warn a seat and a director when its session root passes this many GiB, 0 to never. Nothing is deleted",
				Sources: cli.EnvVars(sessionWarnEnv),
			},
			&cli.Int64Flag{
				Name:    "image-budget",
				Value:   defaultImageBudget,
				Usage:   fmt.Sprintf("bytes of uploads one seat keeps, the oldest removed to make room, at least %d", minImageBudget),
				Sources: cli.EnvVars(imageBudgetEnv),
			},
			&cli.Int64Flag{
				Name:    "file-max-bytes",
				Value:   defaultFileMax,
				Usage:   "bytes one uploaded file holds, never more than --image-budget",
				Sources: cli.EnvVars(fileMaxEnv),
			},
			&cli.DurationFlag{
				Name:    "draft-stash-after",
				Value:   defaultDraftStashAfter,
				Usage:   "stash an unsent draft left untouched this long out of its box, 0 for never",
				Sources: cli.EnvVars(draftStashAfterEnv),
			},
			&cli.DurationFlag{
				Name:    "dismissed-expiry",
				Value:   defaultDismissedExpiry,
				Usage:   "remove a dismissed page this long after its dismissal, unless it is restored first, 0 for never",
				Sources: cli.EnvVars(dismissedExpiryEnv),
			},
			&cli.BoolFlag{
				Name:    "auto-reopen",
				Value:   true,
				Usage:   "when the daemon starts, reopen the seats whose holders a restart ended, 0 for off",
				Sources: cli.EnvVars(autoReopenEnv),
			},
			&cli.DurationFlag{
				Name:    "auto-reopen-window",
				Value:   defaultAutoReopenWindow,
				Usage:   "reopen only seats lost this long before the daemon started",
				Sources: cli.EnvVars(autoReopenWindowEnv),
			},
			&cli.IntFlag{
				Name:    "auto-reopen-per-minute",
				Value:   defaultAutoReopenRate,
				Usage:   "reopen at most this many lost seats a minute",
				Sources: cli.EnvVars(autoReopenRateEnv),
			},
			&cli.StringFlag{
				Name:    "pty-size",
				Value:   string(sizeLatest),
				Usage:   "whose box a session's PTY takes when clients of different sizes attach. latest is the client a person last typed or focused in, largest the biggest box, smallest the smallest",
				Sources: cli.EnvVars(ptySizeEnv),
			},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			peerPorts, err := parsePeerPorts(cmd.StringSlice("peer-port"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			resumeWindow, resumeUntilClose, err := parseResumeWindow(cmd.String("resume-window"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			idleLock, err := parseIdleLock(cmd.String("idle-lock"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			if cmd.Duration("draft-stash-after") < 0 {
				return withExit(exitUsage, fmt.Errorf("--draft-stash-after is how long a draft waits, 0 for never"))
			}
			if cmd.Int("seat-limit") < 0 {
				return withExit(exitUsage, fmt.Errorf("--seat-limit is a count of seats, 0 for no limit"))
			}
			if cmd.Int("session-warn-gb") < 0 {
				return withExit(exitUsage, fmt.Errorf("--session-warn-gb is a size in GiB, 0 to never warn"))
			}
			if cmd.Int64("image-budget") < minImageBudget {
				return withExit(exitUsage, fmt.Errorf("--image-budget is a count of bytes, at least %d", minImageBudget))
			}
			if cmd.Int64("file-max-bytes") < 1 {
				return withExit(exitUsage, fmt.Errorf("--file-max-bytes is a count of bytes, at least 1"))
			}
			ptySize, err := parseSizePolicy(cmd.String("pty-size"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			mesh, err := meshChoice(cmd)
			if err != nil {
				return withExit(exitUsage, err)
			}
			placement, err := parsePlacement(cmd.String("placement"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			seatRoles, err := parseSeatRoles(cmd.StringSlice("seat-roles"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			keepSeats, err := parseRoleList(keepSeatsEnv, cmd.StringSlice("keep-seats"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			hostAliases, err := parseHostAliases(cmd.StringSlice("host-aliases"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			own, err := isolateBesideHost(cmd.String("socket"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			if own != "" {
				fmt.Fprintf(cmd.Root().ErrWriter, "not this host's daemon, so its state is in %s. %s chooses another\n", own, stateDirEnv)
			}
			if besideHostDaemon(cmd.String("socket")) && !cmd.IsSet("mesh") {
				fmt.Fprintln(cmd.Root().ErrWriter, "not this host's daemon, so it links no mesh peers. Pass --mesh on to link them")
			}
			if besideHostDaemon(cmd.String("socket")) && cmd.String("treehouse-broker") == "" && os.Getenv("ATERM_TREEHOUSE_BROKER") != "" {
				fmt.Fprintln(cmd.Root().ErrWriter, "not this host's daemon, so it ignores the seat's Treehouse identity. Pass --treehouse-broker and --treehouse-dir to dial one")
			}
			return runDaemon(daemonOptions{
				Placement:          placement,
				Node:               cmd.String("node"),
				PeerPorts:          peerPorts,
				MeshOff:            mesh == "off",
				MeshPeers:          cmd.StringSlice("mesh-peers"),
				Socket:             cmd.String("socket"),
				Websocket:          cmd.String("websocket"),
				TailnetPort:        cmd.String("tailnet-port"),
				TailnetCertDir:     cmd.String("tailnet-cert-dir"),
				AllowTags:          cmd.StringSlice("allow-tags"),
				AllowOwners:        cmd.StringSlice("allow-owners"),
				CanonicalPinRoles:  cmd.StringSlice("canonical-pin-roles"),
				PinAnchor:          cmd.Bool("pin-anchor"),
				AllowOrigins:       cmd.StringSlice("allow-origins"),
				PasskeyAppOrigins:  cmd.StringSlice("passkey-app-origins"),
				ClientDir:          cmd.String("client-dir"),
				LinksFile:          linksFile(cmd.String("links-config")),
				LinearFile:         linearFile(cmd.String("linear-config")),
				DiscordFile:        connectorFile(cmd.String("discord-config"), "discord.json"),
				LinkPreviews:       cmd.Bool("link-previews"),
				LinkPreviewSkip:    cmd.StringSlice("link-preview-skip"),
				WidgetURLs:         cmd.Bool("widget-urls"),
				ClaudeUsage:        cmd.Bool("claude-usage"),
				WidgetInventory:    widgetInventory(cmd.String("widget-mcp-config")),
				PasskeysFrom:       cmd.String("passkeys-from"),
				Idle:               cmd.Duration("idle"),
				EndSessions:        cmd.Bool("end-sessions"),
				SeatUser:           cmd.String("seat-user"),
				SeatProof:          cmd.String("seat-proof"),
				SentryDSN:          cmd.String("sentry-dsn"),
				VAPIDKey:           cmd.String("vapid-key"),
				ApproveEnrollments: cmd.Bool("approve-enrollments"),
				ResumeWindow:       resumeWindow,
				ResumeUntilClose:   resumeUntilClose,
				IdleLock:           idleLock,
				LoopbackUnlock:     cmd.Bool("loopback-unlock"),
				DraftStashAfter:    cmd.Duration("draft-stash-after"),
				SeatLimit:          int(cmd.Int("seat-limit")),
				SeatRoles:          seatRoles,
				KeepSeats:          keepSeats,
				HostAliases:        hostAliases,
				SeatEnv:            cmd.StringSlice("seat-env"),
				GuardShims:         cmd.String("guard-shims"),
				SessionWarnGB:      int(cmd.Int("session-warn-gb")),
				ImageBudget:        cmd.Int64("image-budget"),
				FileMax:            cmd.Int64("file-max-bytes"),
				DismissedExpiry:    cmd.Duration("dismissed-expiry"),
				AutoReopen: autoReopenSettings{
					Enabled: cmd.Bool("auto-reopen"), Window: cmd.Duration("auto-reopen-window"), PerMinute: int(cmd.Int("auto-reopen-per-minute")),
				},
				PtySize: ptySize,
				Treehouse: treehouseOptions{
					Broker:      cmd.String("treehouse-broker"),
					Accounts:    cmd.String("treehouse-accounts"),
					Dir:         cmd.String("treehouse-dir"),
					Pages:       cmd.String("treehouse-pages"),
					PageLink:    cmd.String("treehouse-page-link"),
					RemoteSeats: cmd.StringSlice("treehouse-remote-seats"),
					ConfigDir:   cmd.String("treehouse-config-dir"),

					ProvisionSecretFile: cmd.String("treehouse-provision-secret-file"),
					Name:                cmd.String("treehouse-name"),
					Substrate:           cmd.String("treehouse-substrate"),
				},
			}, cmd.Root().ErrWriter)
		},
	}
	return command
}

func newSendCommand() *cli.Command {
	return &cli.Command{
		Name:          "send",
		ShellComplete: completeSessionName,
		Usage:         "type a message into another live session, stamped with this session's seat",
		ArgsUsage:     "<role|seat|session>[@host] <message...>",
		Description: "The daemon stamps `[from <role> <identity>]` from this session's token,\n" +
			"so the sender cannot choose that line. A message of `-` reads stdin.\n" +
			"`name@host` reaches a session on a linked host, stamped with this host there.\n" +
			"A message over 256 KiB is refused, so send a file's path instead.\n" +
			"It waits while the operator is typing in the target, or their unsent draft is in its box.",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "launch", Usage: "when no session answers to a role, open one and deliver into it, and exit 1 if it dies first"},
			&cli.StringFlag{Name: "seat", Usage: "the harness --launch or --new opens, the role's own when absent"},
			&cli.BoolFlag{Name: "new", Usage: "open a new instance of the role even when one is live, and deliver into it"},
			&cli.StringFlag{Name: "effort", Usage: "with --launch or --new, open the seat at this effort level (" + strings.Join(effortLevels, ", ") + ") for its session only, claude only. A live seat is set with `treectl effort`"},
			&cli.BoolFlag{Name: "notify-idle", Usage: "type one line into this session when the target next goes idle after the message lands"},
			&cli.BoolFlag{Name: "urgent", Usage: "alert the operator if the target is waiting at a card, instead of only queueing"},
			&cli.BoolFlag{Name: "interrupt", Usage: "stop a busy target's turn with Esc first, so the message is its next prompt. Director only, one live seat on this host"},
			&cli.StringFlag{Name: "ack", Usage: "tell this session when the target has not written back within this long (5m), so a dispatch is never left unanswered"},
			&cli.BoolFlag{Name: "dispatch", Usage: "a dispatch of work: --ack 5m when --ack is absent"},
			&cli.StringFlag{Name: "deadline", Usage: "when the message stops being useful (15m, 16:31Z, or a full time), which alerts like --urgent"},
			&cli.DurationFlag{Name: "wait", Usage: "wait up to this long for delivered or failed, from when a launched instance takes it, 3s when absent, and exit 1 on failed"},
			&cli.BoolFlag{Name: "dry-run", Usage: "print the host the target resolves to and send nothing, so an alias can be checked"},
			&cli.BoolFlag{Name: "json", Usage: "print the message state as JSON"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			args := cmd.Args().Slice()
			if cmd.Bool("dry-run") {
				if len(args) < 1 {
					return withExit(exitUsage, fmt.Errorf("treectl send --dry-run needs a target"))
				}
				route, err := hostRouteOf(args[0])
				if err != nil {
					return err
				}
				if cmd.Bool("json") {
					encoded, _ := json.MarshalIndent(route, "", "  ")
					_, err = fmt.Fprintf(cmd.Root().Writer, "%s\n", encoded)
				} else {
					_, err = fmt.Fprintln(cmd.Root().Writer, describeHostRoute(route))
				}
				return err
			}
			if len(args) < 2 {
				return withExit(exitUsage, fmt.Errorf("treectl send needs a target and a message. `treectl agents` lists targets"))
			}
			body := strings.Join(args[1:], " ")
			if body == "-" {
				// One byte past the limit is enough to know it is over.
				raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxSendBody+1))
				if err != nil {
					return err
				}
				body = string(raw)
			}
			wait := cmd.Duration("wait")
			deadline, err := parseDeadline(cmd.String("deadline"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			ack, err := parseAck(cmd.String("ack"), cmd.Bool("dispatch"))
			if err != nil {
				return withExit(exitUsage, err)
			}
			state, err := sendMessage(args[0], body, sendOptions{Ack: ack, Launch: cmd.Bool("launch"), Fresh: cmd.Bool("new"),
				NotifyIdle: cmd.Bool("notify-idle"), Wait: wait, Seat: cmd.String("seat"),
				Urgent: cmd.Bool("urgent"), Deadline: deadline, Interrupt: cmd.Bool("interrupt"),
				Effort: strings.TrimSpace(cmd.String("effort"))})
			if err != nil {
				return err
			}
			if cmd.Bool("json") {
				encoded, _ := json.MarshalIndent(state, "", "  ")
				_, err = fmt.Fprintf(cmd.Root().Writer, "%s\n", encoded)
			} else {
				_, err = fmt.Fprintln(cmd.Root().Writer, describeMessage(state))
			}
			asked := wait > 0 || cmd.Bool("launch") || cmd.Bool("new")
			if err == nil && asked && state.State == "failed" {
				err = fmt.Errorf("the message failed: %s", state.Reason)
			}
			return err
		},
	}
}

// sendOptions are the choices a send takes beyond its target and body.
type sendOptions struct {
	Launch, Fresh, NotifyIdle bool
	Wait                      time.Duration
	// Seat is the harness a launch opens, empty for the role's own.
	Seat string
	// Urgent and Deadline alert the operator while the target waits at a card.
	Urgent    bool
	Deadline  *time.Time
	Interrupt bool
	// Ack is how long the target has to write back before the sender is told (COI-5985).
	Ack time.Duration
	// Effort is the level a launch opens its seat at, empty for the role's own.
	Effort string
}

// parseAck reads --ack as a duration, 5m for a bare --dispatch, and zero for neither.
func parseAck(text string, dispatch bool) (time.Duration, error) {
	if text == "" {
		if dispatch {
			return defaultAckWithin, nil
		}
		return 0, nil
	}
	within, err := time.ParseDuration(text)
	if err != nil || within <= 0 || within > maxAckWithin {
		return 0, fmt.Errorf("ack: %q should be a duration from 1s to %s, such as 5m", text, maxAckWithin)
	}
	return within, nil
}

// parseDeadline reads a deadline as a timer reads its due time, nil for none.
func parseDeadline(text string) (*time.Time, error) {
	if text == "" {
		return nil, nil
	}
	at, err := parseDue(time.Now(), text)
	if err != nil {
		return nil, fmt.Errorf("deadline: %w", err)
	}
	return &at, nil
}

// sendMessage is the one path both front doors take, the CLI and the MCP
// tool, so the two cannot drift.
func sendMessage(target, body string, opts sendOptions) (peerMessage, error) {
	if len(body) > maxSendBody {
		return peerMessage{}, errSendTooLong()
	}
	if opts.Seat != "" && !isNativeHarness(opts.Seat) {
		return peerMessage{}, withExit(exitUsage, fmt.Errorf("no harness named %q", opts.Seat))
	}
	if opts.Effort != "" {
		if !opts.Launch && !opts.Fresh {
			return peerMessage{}, withExit(exitUsage, errors.New(
				"--effort sets the level of a seat a send opens, so it takes --launch or --new. `treectl effort` sets a live seat's"))
		}
		if err := checkEffort(opts.Seat, opts.Effort); err != nil {
			return peerMessage{}, withExit(exitUsage, err)
		}
	}
	remote := strings.Contains(target, "@")
	// Ahead of the daemon, which would hold the message three minutes for a
	// session that can never open (COI-2668). A remote launch is that host's to check.
	if (opts.Fresh || opts.Launch) && !remote {
		if err := checkDefaultWorkingDirectory(); err != nil {
			return peerMessage{}, err
		}
	}
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return peerMessage{}, withExit(exitUsage, fmt.Errorf(
			"%s is unset: treectl send speaks for a session treehouse launched, so run it from inside one", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return peerMessage{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if opts.Fresh && !slices.Contains(c.features, sendNewFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon predates new-instance sends and would deliver " +
			"to the live session. It restarts on the upgraded binary after five idle minutes")
	}
	if opts.Wait > 0 && !slices.Contains(c.features, sendWaitFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon predates send --wait and would answer after 3 seconds. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	if remote && !slices.Contains(c.features, meshFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon has no mesh, so it cannot send to another host. " +
			"Upgrade it, or check it does not run with --mesh off")
	}
	if opts.NotifyIdle && !slices.Contains(c.features, sendIdleFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon predates send --notify-idle and would send no notice. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	if (opts.Urgent || opts.Deadline != nil) && !slices.Contains(c.features, sendAlertFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon predates urgent sends and would alert nobody. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	if opts.Ack > 0 && !slices.Contains(c.features, ackFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon predates send --ack and would watch for no answer. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	if opts.Effort != "" && !slices.Contains(c.features, effortFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon predates --effort and would open the seat at the role's own level. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	if opts.Interrupt && !slices.Contains(c.features, sendInterruptFeature) {
		return peerMessage{}, fmt.Errorf("the running treehouse daemon predates send --interrupt and would only queue. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "send", Token: token, Target: target, Body: body, Launch: opts.Launch, New: opts.Fresh,
		NotifyIdle: opts.NotifyIdle, Wait: int(math.Ceil(opts.Wait.Seconds())), Seat: opts.Seat,
		Urgent: opts.Urgent, Deadline: opts.Deadline, Interrupt: opts.Interrupt, Ack: int(math.Ceil(opts.Ack.Seconds())),
		Effort: opts.Effort})
	if err != nil {
		if reply.Code != 0 {
			return peerMessage{}, withExit(reply.Code, err)
		}
		return peerMessage{}, err
	}
	if reply.Message == nil {
		return peerMessage{}, fmt.Errorf("the daemon answered without a message state")
	}
	state := *reply.Message
	// A remote host opens its own seats, so this side only listens for how it went.
	elsewhere := strings.Contains(state.Target, "@")
	if state.State != "launching" || (elsewhere && !slices.Contains(c.features, sendOutcomeFeature)) {
		return state, nil
	}
	// --wait counts from when the new instance takes the message, since the launch
	// itself is bounded and would otherwise eat the whole wait (COI-3966).
	outcome := launchOutcomeWait
	if opts.Wait > 0 {
		outcome = launchWait
	}
	// Subscribe before launching, and read the watch during it: an unread watch
	// fills with sessions frames and the daemon drops it (COI-2300).
	watch, err := dialDaemon(false)
	if err == nil {
		defer watch.Close()
		err = watch.write(frame{Type: "subscribe", ID: randomID(6), Channel: "sessions"})
	}
	var adopted chan peerMessage
	if err == nil {
		adopted = make(chan peerMessage, 1)
		go func() { adopted <- awaitSession(watch, state, outcome, sendWaitLimit(opts.Wait)) }()
	}
	if !elsewhere {
		open := func() error { return openRole(state.Target, opts.Seat) }
		if opts.Effort != "" {
			open = func() error { return openRoleAt(state.Target, opts.Seat, opts.Effort) }
		}
		if launchErr := open(); launchErr != nil {
			return state, fmt.Errorf("the message waits for %s, but opening it failed: %w", target, launchErr)
		}
	}
	if adopted == nil {
		return state, nil
	}
	// awaitSession returns by its own deadline, and this only backs it up.
	select {
	case state = <-adopted:
	case <-time.After(outcome + sendWaitLimit(opts.Wait) + time.Second):
	}
	return state, nil
}

// sendWaitLimit is the --wait a sender asked for, held to what the daemon itself waits.
func sendWaitLimit(wait time.Duration) time.Duration {
	if wait <= 0 {
		return 0
	}
	return min(wait, maxSendWait)
}

// openRole is launchRole, replaceable so a test can open the role itself.
var openRole = launchRole

// openRoleAt is launchRoleAt, replaceable for the same reason.
var openRoleAt = launchRoleAt

// awaitSession reads until delivered, failed or limit, so a dying seat is reported
// (COI-4702). With a wait, the clock restarts when the new instance takes the message.
func awaitSession(watch *conn, state peerMessage, limit, wait time.Duration) peerMessage {
	_ = watch.raw.SetReadDeadline(time.Now().Add(limit))
	handed := false
	for {
		event, err := watch.read()
		if err != nil {
			return state
		}
		if event.Type != "message" || event.Message == nil || event.Message.ID != state.ID {
			continue
		}
		state = *event.Message
		if finalState(state.State) {
			return state
		}
		if state.Session != "" && wait > 0 && !handed {
			handed = true
			_ = watch.raw.SetReadDeadline(time.Now().Add(wait))
		}
	}
}

// launchRole opens the role through this binary, so the roster check is the
// ordinary one. Headless, since nobody is at a launch the daemon starts.
func launchRole(role, seat string) error {
	return runSelf(launchRoleArgs(role, seat))
}

// launchRoleAt is launchRole at an effort level the sender named, for that seat only.
func launchRoleAt(role, seat, effort string) error {
	return runSelf(launchRoleArgs(role, seat, "--effort", effort))
}

// reopenSeat resumes a closed seat's conversation through this binary, the
// launch `treectl resume --headless` makes, in bypass for claude.
func reopenSeat(entry ledgerEntry) error {
	args, err := resumeArgs(entry, readLedger(ledgerDir()), true, false)
	if err != nil {
		return err
	}
	return runSelf(append(args, harnessArgs(entry.Seat, defaultPermissionMode, nil)...))
}

func runSelf(args []string) error {
	if err := refuseDroppedOverrides(os.Environ()); err != nil {
		return err
	}
	self, err := runnableSelf()
	if err != nil {
		return err
	}
	command := exec.Command(self, args...)
	// The daemon and a shadow seat both launch from an environment whose home
	// is not the projects root's, so the child starts on the canonical one.
	if environ := canonicalEnviron(os.Environ(), readCanonicalLaunch()); environ != nil {
		command.Env = environ
	}
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func launchRoleArgs(role, seat string, flags ...string) []string {
	args := append([]string{"--headless"}, flags...)
	args = append(args, role)
	if seat != "" {
		args = append(args, seat)
	}
	return args
}

func describeMessage(state peerMessage) string {
	where := state.Session
	if where == "" {
		where = state.Target
	}
	line := fmt.Sprintf("%s %s to %s", state.State, state.ID, where)
	if state.Reason != "" {
		line += ": " + state.Reason
	}
	return line
}

func newAgentsCommand() *cli.Command {
	return &cli.Command{
		Name:  "agents",
		Usage: "list the live sessions the daemon holds, the targets `treectl send` takes",
		Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "machine-readable, as " + agentsFormat}},
		Action: func(_ context.Context, cmd *cli.Command) error {
			views, features, err := listLive()
			if err != nil {
				return err
			}
			writer := cmd.Root().Writer
			if cmd.Bool("json") {
				doc := agentsDocument(views, remoteOf(features))
				doc.MailDurable = slices.Contains(features, durableMailFeature)
				encoded, _ := json.MarshalIndent(doc, "", "  ")
				_, err := fmt.Fprintf(writer, "%s\n", encoded)
				return err
			}
			remote := remoteOf(features)
			if len(views) == 0 && len(remote) == 0 {
				_, err := fmt.Fprintln(writer, "no live session")
				return err
			}
			self := os.Getenv(sessionNameEnv)
			for _, view := range views {
				marker := " "
				if view.Name == self {
					marker = "*"
				}
				fmt.Fprintf(writer, "%s %-32s %-16s %-8s %s\n", marker, view.Name, view.Identity, view.Seat, agentState(view))
			}
			for _, seat := range remote {
				writeRemoteSeat(writer, seat)
			}
			return nil
		},
	}
}

// writeRemoteSeat is one linked host's seat on the agents list, its lane note last.
func writeRemoteSeat(w io.Writer, seat meshSeat) {
	state := seat.State
	if seat.SameNode {
		state = strings.TrimSpace(state + " (this machine)")
	}
	if seat.Activity != "" {
		state += ", doing " + strconv.Quote(seat.Activity)
	}
	fmt.Fprintf(w, "  %-32s %-16s %-8s %s\n", seat.To, seat.Identity, seat.Seat, state)
}

type agentsDoc struct {
	Format string `json:"format"`
	Self   string `json:"self,omitempty"`
	// MailDurable says the running daemon keeps queued messages over a restart.
	MailDurable bool          `json:"mail_durable,omitempty"`
	Sessions    []sessionView `json:"sessions"`
	// Remote is the linked hosts' sessions, apart so no reader counts them as this host's.
	Remote []meshSeat `json:"remote,omitempty"`
}

func agentsDocument(views []sessionView, remote []meshSeat) agentsDoc {
	return agentsDoc{Format: agentsFormat, Self: os.Getenv(sessionNameEnv), Sessions: views, Remote: remote}
}

// remoteOf is the linked hosts' sessions, none from a daemon without the mesh.
func remoteOf(features []string) []meshSeat {
	if !slices.Contains(features, meshFeature) {
		return nil
	}
	c, err := dialDaemon(false)
	if err != nil {
		return nil
	}
	defer c.Close()
	reply, err := c.request(frame{Type: "list", Mesh: true, Token: strings.TrimSpace(os.Getenv(sessionTokenEnv))})
	if err != nil {
		return nil
	}
	return reply.Remote
}

func agentState(view sessionView) string {
	parts := []string{}
	if view.State != "" {
		parts = append(parts, agentStateWord(view))
	} else if !view.Ready {
		parts = append(parts, "starting")
	}
	if words := limitWords(view.Limit, time.Local); words != "" {
		parts = append(parts, words)
	}
	if len(view.Degraded) > 0 {
		parts = append(parts, "degraded: "+strings.Join(view.Degraded, " "))
	}
	if view.Drafted {
		parts = append(parts, "operator drafting")
	}
	if view.Pending > 0 {
		held := fmt.Sprintf("%d pending", view.Pending)
		if len(view.PendingFrom) > 0 {
			held += " from " + strings.Join(view.PendingFrom, ", ")
		}
		parts = append(parts, held)
	}
	if len(view.Timers) > 0 {
		parts = append(parts, fmt.Sprintf("%d timer(s), next %s", len(view.Timers), view.Timers[0].Due.UTC().Format("15:04Z")))
	}
	parts = append(parts, fmt.Sprintf("%d client(s), up %s", view.Clients, time.Since(view.Started).Round(time.Second)))
	if view.Ref != "" {
		parts = append(parts, "ref "+view.Ref)
	}
	return strings.Join(parts, ", ")
}

// agentStateWord is the screen state for a line, with how long a quiet session
// has been quiet, since "idle for a minute" and "idle for an hour" differ.
func agentStateWord(view sessionView) string {
	switch view.State {
	case statePrompt:
		return "waiting on a prompt"
	case stateIdle:
		return fmt.Sprintf("idle %s", (time.Duration(view.QuietSeconds) * time.Second).String())
	}
	return view.State
}

// limitWords is a usage limit in the reader's local time, empty for none.
func limitWords(limit *limitView, zone *time.Location) string {
	if limit != nil && limit.Card {
		return "at the usage-limit menu" + limitReset(limit, zone)
	}
	switch {
	case limit == nil:
		return ""
	case limit.Until == nil:
		return "usage limit, reset time unknown"
	case limit.Over:
		return "usage limit over at " + limit.Until.In(zone).Format(time.Kitchen)
	}
	return "usage limit until " + limit.Until.In(zone).Format(time.Kitchen)
}

// limitReset is when a limit menu's limit resets, and whether that has passed.
func limitReset(limit *limitView, zone *time.Location) string {
	switch {
	case limit.Until == nil:
		return ", reset time unknown"
	case limit.Over:
		return ", limit over at " + limit.Until.In(zone).Format(time.Kitchen)
	}
	return ", limit until " + limit.Until.In(zone).Format(time.Kitchen)
}

func listAgents() ([]sessionView, error) {
	views, _, err := listLive()
	return views, err
}

// listLive is the live sessions and the features of the daemon that holds them.
func listLive() ([]sessionView, []string, error) {
	c, err := dialDaemon(false)
	if err != nil {
		// No daemon means no session it holds, which is an answer, not a fault.
		return nil, nil, nil
	}
	defer c.Close()
	reply, err := c.request(frame{Type: "list", Token: strings.TrimSpace(os.Getenv(sessionTokenEnv))})
	if err != nil {
		return nil, nil, err
	}
	return reply.Sessions, c.features, nil
}

// askChoice puts a call's questions to whoever is at a client and waits for the
// picks, or for the daemon to say they are still waiting. Both front doors take it.
func askChoice(ctx context.Context, asks []choiceAsk) (choiceAnswer, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return choiceAnswer{}, withExit(exitUsage, fmt.Errorf(
			"%s is unset: treectl ask speaks for a session treehouse launched, so run it from inside one", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return choiceAnswer{}, withExit(exitMissing, err)
	}
	defer c.Close()
	// A call the harness gave up on hangs up, so the daemon types the answer in later.
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if asks[0].Relay && !slices.Contains(c.features, askRelayFeature) {
		return choiceAnswer{}, withExit(exitUsage, fmt.Errorf(
			"this treehouse daemon predates send_user_question, so the director would get no button to your question. Use ask_choice, or restart the daemon on a newer treehouse"))
	}
	message := frame{Type: "ask", Token: token, Ask: &asks[0]}
	if len(asks) > 1 {
		if !slices.Contains(c.features, askPendingFeature) {
			return askOneByOne(ctx, asks)
		}
		message.Ask, message.Asks = nil, asks
	}
	reply, err := c.request(message)
	if err != nil {
		if reply.Code != 0 {
			return choiceAnswer{}, withExit(reply.Code, err)
		}
		return choiceAnswer{}, err
	}
	if reply.Answer == nil {
		return choiceAnswer{}, fmt.Errorf("the daemon settled the ask without an answer")
	}
	return *reply.Answer, nil
}

// askOneByOne asks a daemon that predates `asks`, which a new binary meets until
// the daemon restarts.
func askOneByOne(ctx context.Context, asks []choiceAsk) (choiceAnswer, error) {
	var answered []askedAnswer
	for _, one := range asks {
		answer, err := askChoice(ctx, []choiceAsk{one})
		if err != nil || answer.State != "answered" {
			answer.Answers = answered
			return answer, err
		}
		answered = append(answered, askedAnswer{Question: one.Question, Header: one.Header,
			Picks: answer.Picks, Labels: answer.Labels, Text: answer.Text, ShownOn: answer.CardSeat})
	}
	return choiceAnswer{State: "answered", Answers: answered}, nil
}

// withdrawAsk takes back this seat's pending questions, the named one or all.
func withdrawAsk(id string) (string, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return "", withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, askPendingFeature) {
		return "", withExit(exitUsage, fmt.Errorf("this treehouse daemon predates withdraw_question, so restart it on a newer treehouse"))
	}
	reply, err := c.request(frame{Type: "withdraw_ask", Token: strings.TrimSpace(os.Getenv(sessionTokenEnv)), AskID: id})
	if err != nil {
		if reply.Code != 0 {
			return "", withExit(reply.Code, err)
		}
		return "", err
	}
	return reply.Text, nil
}

func newAskCommand() *cli.Command {
	return &cli.Command{
		Name:      "ask",
		Usage:     "put a multiple-choice question to the operator's client and print the pick",
		ArgsUsage: "<question> <option[::description]>...",
		Description: "The daemon stamps the asking seat from this session's token and shows the\n" +
			"question on every attached client. It exits 1 when the ask is dismissed, or is\n" +
			"still waiting, in which case the answer is later typed into the session.",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "header", Usage: "a short label above the question"},
			&cli.BoolFlag{Name: "other", Value: true, Usage: "allow a free-text answer, on unless --other=false"},
			&cli.BoolFlag{Name: "multi", Usage: "allow more than one pick"},
			&cli.BoolFlag{Name: "json", Usage: "print the answer as JSON"},
			&cli.StringFlag{Name: "withdraw", Usage: "take back a waiting question by its id, or `all`, instead of asking"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			writer := cmd.Root().Writer
			if id := cmd.String("withdraw"); id != "" {
				if id == "all" {
					id = ""
				}
				done, err := withdrawAsk(id)
				if err == nil {
					fmt.Fprintln(writer, done)
				}
				return err
			}
			args := cmd.Args().Slice()
			if len(args) < 1 {
				return withExit(exitUsage, fmt.Errorf("treectl ask needs a question"))
			}
			ask := choiceAsk{Question: args[0], Header: cmd.String("header"), AllowOther: cmd.Bool("other"), Multi: cmd.Bool("multi")}
			for _, raw := range args[1:] {
				label, description, _ := strings.Cut(raw, "::")
				ask.Options = append(ask.Options, choiceOption{Label: label, Description: description})
			}
			answer, err := askChoice(ctx, []choiceAsk{ask})
			if err != nil {
				return err
			}
			if cmd.Bool("json") {
				encoded, _ := json.MarshalIndent(answer, "", "  ")
				fmt.Fprintf(writer, "%s\n", encoded)
			} else {
				for _, label := range answer.Labels {
					fmt.Fprintln(writer, label)
				}
				if answer.Text != "" {
					fmt.Fprintln(writer, answer.Text)
				}
			}
			if answer.State != "answered" {
				return fmt.Errorf("the ask was %s: %s", strings.ReplaceAll(answer.State, "_", " "), answer.Reason)
			}
			return nil
		},
	}
}
