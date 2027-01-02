// The mock host: scripted sessions shaped like aterm.daemon.v1, for working on
// the surface with no daemon running. Nothing here reaches a real PTY.
import { MOCK_PAGE_HTML, MOCK_PAGE_ID, MOCK_PAGE_SEAT, mockPageOn } from "./mock-page";
import { SeatFileRefused, type SeatFileChannel } from "./seat-files";
import rosterJson from "./fixtures/roster.json";
import { envelope } from "./messages";
import { FEEDBACK_TEXT_MAX, feedbackRefusal } from "./feedback";
import { IMAGE_UPLOAD_MAX_BYTES, imageRefusal } from "./images";
import { ImageReadRefused } from "./sent-images";
import { MOCK_FILES } from "./fixtures/mock-media";
import { mediaRefusal } from "./media";
import type { PreviewChannel } from "./link-preview";
import { demoLinear, mockLinearChannel } from "../testing/mock-linear";
import type { LinearChannel } from "./linear";
import type { Ask, ContextReading, DeadSeat, DiscordChannel, HostConnection, FeedbackChannel, HostEvent, FileChannel, ImageChannel, LinkedSeat, MachineKindChannel, MediaChannel, PasskeyChannel, PeerMessage, Session, TerminalChannel, TranscriptChannel } from "./protocol";
import type { TranscriptItem } from "./transcript";
import type { MachineKind } from "./machine-kind";
import { Refusal, typingNotice } from "./typing";
import { parseRoster } from "./roster";
import { CLAUDE_BOX, CLAUDE_DIALOG, CLAUDE_MCP_FORM, CLAUDE_UNCHECKED_SCRIPT, drawHarness, loginFrame, type Frame, type LoginStage } from "./mock-harness";
import { mockLogins } from "./mock-logins";
import { mockNotes } from "./mock-notes";
import { mockDrafts } from "./mock-drafts";
import { runShellLine, SHELL_PROMPT, type ShellStep } from "./mock-shell";
import { terminalRefusal } from "./daemon-host";
import type { ListedTerminal } from "./terminals";
import type { SeatHints } from "./slash";

const DIM = "\x1b[2m";
const RESET = "\x1b[0m";
const PROMPT = "\r\n› ";

const scripts: Record<string, string[]> = {
  "frontend-eng": ["› check the hosts page with the daemon down", `${DIM}● playwright browser_snapshot${RESET}`, "The alert is announced before the host list."],
  "eng-platform": ["› build the websocket session channel", `${DIM}• edit aterm/daemon_ws.go (+84 -0)${RESET}`, `${DIM}• run go test ./aterm/...${RESET}  ok`],
  "sysadmin-senior": ["› how is kai-server doing?", "Root disk is at 74.6%: 364 of 515 GB used.", "Memory is at 53.6% of 33.3 GB."],
  scientist: ["› run the latency sweep", `${DIM}● route 4 of 12, measuring${RESET}`],
};

/** What a turn adds to a mock seat's context, so the meter is seen to move. */
const TURN_TOKENS = 3000;

// The one code the signed-out mock seat accepts. Any other draws the refusal.
const MOCK_CODE = "demo-code#demo-state";
const LOGIN_SEAT = "scientist-heron-ox-lg01";
// A Claude seat held on a shell script the harness could not check (COI-6482).
const UNCHECKED_SEAT = "sysadmin-senior-turtle-ox-pm55";

// The warnings Kai saw a terminal print on 2026-11-30, on the mock's first claude seat.
const NOTICE_SEAT = "frontend-eng-imp-dragonfly-dj99";
const MOCK_NOTICES = ["1 MCP server needs authentication · run /mcp", "3 instruction files add up to 157.7k chars, over the 150.0k-char total limit"];

function session(id: string, role: string, seat: string, identity: string, state: Session["state"], pending = 0, context?: ContextReading): Session {
  return { id, role, seat, identity, state, pending, drafting: false, paste: true, degraded: [], ...(context ? { context } : {}) };
}

// A seat's own line about its work, set this many seconds ago.
const said = (text: string, age: number) => ({ activity: { text, at: Date.now() - age * 1000 } });

// Each mode reaches one pane state without a daemon. They script COI-2498's frame, with
// the list ahead of the `spawned` reply and the exit, the order hardest on the pane.
export type TerminalMode = "ok" | "early" | "off" | "refuse" | "remote" | "silent" | "mute" | "locked";

const TERMINAL_MODES: readonly TerminalMode[] = ["ok", "early", "off", "refuse", "remote", "silent", "mute", "locked"];

/** `?terminals=refuse` on the page picks a mode. Anything else is the working one. */
export function terminalModeFrom(search: string): TerminalMode {
  const asked = new URLSearchParams(search).get("terminals");
  return TERMINAL_MODES.find((mode) => mode === asked) ?? "ok";
}

/** `?notices=1` gives one claude seat the two harness warnings Kai saw (COI-4116). */
export function noticesFrom(search: string): boolean {
  return new URLSearchParams(search).get("notices") === "1";
}

/** `?dead=1` lists one seat whose holder died, as the daemon does (COI-3799). */
export function deadSeatsFrom(search: string): boolean {
  return new URLSearchParams(search).get("dead") === "1";
}

function isImage(head: Uint8Array): boolean {
  const starts = (...bytes: number[]) => bytes.every((byte, at) => head[at] === byte);
  return starts(0x89, 0x50, 0x4e, 0x47) || starts(0xff, 0xd8, 0xff) || starts(0x47, 0x49, 0x46, 0x38) || (starts(0x52, 0x49, 0x46, 0x46) && head[8] === 0x57 && head[9] === 0x45);
}

// The seat the mock's shared files come from.
const MEDIA_SEAT = "frontend-eng-imp-dragonfly-dj99";

function mockMediaOn(): boolean {
  try {
    return localStorage.getItem("aterm.mock-media") === "1";
  } catch {
    return false;
  }
}

// With `aterm.mock-media-ask` too, the seat asks about a frame and focuses it (COI-3895).
function mockMediaAskOn(): boolean {
  try {
    return localStorage.getItem("aterm.mock-media-ask") === "1";
  } catch {
    return false;
  }
}

// Off unless asked for, so the screen-only journeys keep the screen (COI-4091).
function mockTranscriptOn(): boolean {
  try {
    return localStorage.getItem("aterm.mock-transcript") === "1";
  } catch {
    return false;
  }
}

// A seat another seat started, and its answer. The rest have nothing for Focus.
const STARTED_BY_PEER = "eng-platform-beetle-ox-gd85";
const PEER_TURN: TranscriptItem[] = [
  { id: "p1", kind: "peer", text: "[from frontend-eng Imp-Dragonfly] Can you rebuild the dev-base image?", from: { role: "frontend-eng", identity: "Imp-Dragonfly" } },
  { id: "p2", kind: "tool", tool: { name: "Skill", class: "other", summary: "Skill", ok: true }, for: "p1" },
  { id: "p4", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran grep -rnE 'dev-base|ARG BASE' docker/ .github/workflows/ --include=*.yml", ok: true }, for: "p1" },
  { id: "p5", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran just dev-base-build", fullSummary: "Ran cd /tmp/aterm-mock/agentic-os && just dev-base-build", ok: true }, for: "p1" },
  { id: "p3", kind: "reply", text: "Rebuilt and pushed. The new tag is on the registry.", complete: true, for: "p1" },
  // An address you sent, which gets a preview card (COI-4809).
  { id: "u1", kind: "prompt", text: "Match the vines in https://example.com/vines" },
  // The daemon's own notice, which draws the treehouse icon for its sender (COI-4505).
  { id: "d1", kind: "peer", text: "[from aterm daemon] game-dev-fearless-whale is idle", from: { role: "aterm", identity: "daemon" } },
  // A line Kai ran with "!", as Claude Code records it (COI-4149).
  { id: "b1", kind: "prompt", text: "<bash-input> gcloud projects list</bash-input>" },
  { id: "b2", kind: "prompt", text: "<bash-stdout>PROJECT_ID  NAME      PROJECT_NUMBER\ncoilyco     coilyco   746076889816\ndefault-1   Default   499196345540\nthird       Third     1\nfourth      Fourth    2</bash-stdout><bash-stderr>Listed 4 items.</bash-stderr>" },
];

const MOCK_REPOS: Record<string, Record<string, string>> = {
  "acme/widgets-with-a-long-repository-name": {
    "AGENTS.md": "---\nward:\n  workflow: pull-request-and-merge\n---\n# Agent instructions\n\nRoute every command through the `justfile`.\n\n* Commit to a task branch.\n* See https://example.com/a/very/long/address/that/has/to/wrap/on/a/phone\n\n```\njust aterm-client-check --and-a-flag-long-enough-to-scroll-sideways\n```",
    "README.md": "# Widgets",
    "docs/a-rather-long-document-name-that-wraps.md": "# A document",
    "docs/build.md": "# Building",
  },
  "acme/gadgets": { "AGENTS.md": "# Gadgets" },
};

export class MockHost implements HostConnection {
  readonly canLaunch = true;
  readonly readsHarness = true;
  readonly cancelTimer = async (timerId: string): Promise<void> => {
    await new Promise((resolve) => setTimeout(resolve, 200));
    this.sessions = this.sessions.map((each) => (each.timers ? { ...each, timers: each.timers.filter((timer) => timer.id !== timerId) } : each));
    this.emit({ type: "sessions", sessions: this.sessions });
  };
  readonly canReopen: boolean;
  readonly canDismiss: boolean;
  readonly canDismissNotice: boolean;
  private dead: DeadSeat[] = [];
  private kind: MachineKind = "personal";
  // The daemon judges a set as typing, so the locked mock refuses it the same way.
  readonly machineKind: MachineKindChannel = {
    set: async (kind) => {
      await new Promise((resolve) => setTimeout(resolve, 200));
      if (this.terminalMode === "locked") throw new Refusal(typingNotice({ allowed: false, reason: "peer_unread" }), "peer_unread");
      this.kind = kind;
      this.emit({ type: "machine_kind", kind });
      return kind;
    },
  };
  // Off unless asked for: no daemon shares files yet, and this host scripts what one has.
  readonly media?: MediaChannel = mockMediaOn()
    ? {
        read: async (item) => {
          const file = MOCK_FILES.find((each) => each.id === item.id);
          if (!file) throw new Error(mediaRefusal("media_unknown"));
          await new Promise((resolve) => setTimeout(resolve, 300));
          return new Blob([Uint8Array.from(atob(file.base64), (char) => char.charCodeAt(0))], { type: file.mime });
        },
      }
    : undefined;
  // A seat with two checkouts, so the list and the reader both draw.
  readonly seatFiles: SeatFileChannel = {
    list: async () => {
      await new Promise((resolve) => setTimeout(resolve, 150));
      return Object.entries(MOCK_REPOS).map(([repo, files]) => ({ repo, branch: "main", files: Object.entries(files).map(([path, text]) => ({ path, size: text.length })) }));
    },
    read: async (_sessionId, repo, path) => {
      await new Promise((resolve) => setTimeout(resolve, 150));
      const text = MOCK_REPOS[repo]?.[path];
      if (text === undefined) throw new SeatFileRefused("no_file");
      return { repo, branch: "main", path, text, updatedAt: Date.now() - 240_000, redacted: false };
    },
  };
  // Words a person sends from a mock page, kept for a test or a look at the console.
  readonly pageReplies: string[] = [];
  readonly pageReply?: (artifactId: string, text: string) => Promise<{ delivered: boolean }> = mockPageOn()
    ? async (_artifactId, text) => {
        await new Promise((resolve) => setTimeout(resolve, 200));
        this.pageReplies.push(text);
        return { delivered: true };
      }
    : undefined;
  readonly publishedReply = this.pageReply;
  readonly terminals?: TerminalChannel;
  // The remote mode has a passkey that, once asserted, lets the next shell open.
  private proven = false;
  readonly passkey?: PasskeyChannel;
  readonly transcripts?: TranscriptChannel = mockTranscriptOn()
    ? {
        read: async (sessionId, options) => {
          await new Promise((resolve) => setTimeout(resolve, 150));
          const items = options?.since ? [] : sessionId === STARTED_BY_PEER ? PEER_TURN : [];
          return { session: sessionId, reader: "claude", items, cursor: "mock-end", more: false, updatedAt: Date.now() };
        },
      }
    : undefined;
  // The daemon's rules (references/image-upload.md): bytes set the type, 3 MB, any count.
  readonly images: ImageChannel = {
    maxBytes: IMAGE_UPLOAD_MAX_BYTES,
    upload: async (sessionId, image) => {
      const head = new Uint8Array(await image.slice(0, 12).arrayBuffer());
      const refused = !isImage(head) ? "not_an_image" : image.size > IMAGE_UPLOAD_MAX_BYTES ? "too_large" : null;
      if (refused) throw new Error(imageRefusal(refused) ?? "The host refused the image.");
      const held = (this.uploads.get(sessionId) ?? 0) + 1;
      this.uploads.set(sessionId, held);
      await new Promise((resolve) => setTimeout(resolve, 400));
      const path = `/tmp/aterm-mock/images/${sessionId}-1/${String(held).padStart(4, "0")}.png`;
      this.uploaded.set(path, image);
      return path;
    },
    // The daemon serves only the seat's own directory. The mock sends no smaller copy.
    read: async (sessionId, path) => {
      await new Promise((resolve) => setTimeout(resolve, 300));
      if (!path.startsWith(`/tmp/aterm-mock/images/${sessionId}-1/`) || path.includes("/../")) throw new ImageReadRefused("bad_path");
      const held = this.uploaded.get(path);
      if (!held) throw new ImageReadRefused("image_gone");
      return held;
    },
  };
  private uploaded = new Map<string, Blob>();
  // The daemon's `file_upload` in the dev host: 100 MB, and slow enough to watch.
  readonly files: FileChannel = {
    maxBytes: 100_000_000,
    upload: async (sessionId, source, progress, signal) => {
      for (let sent = 0; sent < source.size; ) {
        if (signal?.aborted) throw new Error("Upload cancelled.");
        await new Promise((resolve) => setTimeout(resolve, 100));
        sent = Math.min(source.size, sent + 1_000_000);
        progress(sent);
      }
      return `/tmp/aterm-mock/images/${sessionId}-1/0000-${source.name.replace(/[^A-Za-z0-9._-]+/g, "-")}`;
    },
  };
  // COI-3345's frames, scripted before the daemon has them, under the image rules above.
  readonly feedback: FeedbackChannel = {
    maxBytes: IMAGE_UPLOAD_MAX_BYTES,
    send: async (report, progress) => {
      if (report.text.length > FEEDBACK_TEXT_MAX) throw new Error(feedbackRefusal("text_too_long") ?? "The host refused the note.");
      for (const [done, image] of report.images.entries()) {
        const head = new Uint8Array(await image.slice(0, 12).arrayBuffer());
        const refused = !isImage(head) ? "not_an_image" : image.size > IMAGE_UPLOAD_MAX_BYTES ? "too_large" : null;
        if (refused) throw new Error(imageRefusal(refused) ?? "The host refused the screenshot.");
        progress?.(done, report.images.length);
        await new Promise((resolve) => setTimeout(resolve, 250));
      }
      progress?.(report.images.length, report.images.length);
      await new Promise((resolve) => setTimeout(resolve, 250));
      this.reports += 1;
      return `fb-mock-${String(this.reports).padStart(4, "0")}`;
    },
  };
  private reports = 0;
  private uploads = new Map<string, number>();
  private shells = new Map<string, { label: string; line: string }>();
  private nextShell = 0;
  private listeners = new Set<(event: HostEvent) => void>();
  private timers: ReturnType<typeof setTimeout>[] = [];
  private roles = parseRoster(rosterJson);
  // Real-shaped names: one role on two harnesses, and a degraded start.
  private sessions: Session[] = [
    { ...said("Checking whether a card's text box keeps focus on a phone", 40), ...session("frontend-eng-imp-dragonfly-dj99", "frontend-eng", "claude", "Imp-Dragonfly", "idle", 0, { tokens: 84_200, source: "claude" }), harness: { mode: "bypassPermissions", model: "claude-sonnet-5-5", effort: "high" }, timers: [{ id: "timer-1a2b3c4d", due: Date.now() + 26 * 60_000, note: "merge the client pull request if CI is green, then tell prod-director" }, { id: "timer-5e6f7a8b", due: Date.now() + 19 * 3_600_000, note: "read the overnight error count" }] },
    { ...session("eng-platform-beetle-ox-gd85", "eng-platform", "codex", "Beetle-Ox", "working", 0, { tokens: 116_857, window: 258_400, source: "codex" }), ...said("COI-4982: host goose and opencode to LiteLLM", 90) },
    { ...session("eng-platform-beetle-ox-eb64", "eng-platform", "claude", "Beetle-Ox", "idle", 0, { tokens: 535_004, source: "claude" }), ...said("Waiting for the daemon to come back after its restart", 3 * 3600) },
    { ...session("sysadmin-senior-turtle-ox-gj84", "sysadmin-senior", "goose", "Turtle-Ox", "idle", 0, { tokens: 4_260, window: 1_000_000, source: "proxy" }), degraded: ["host-converge", "telemetry"] },
    session("scientist-frog-ox-va67", "scientist", "claude", "Frog-Ox", "working", 1),
    { ...session(UNCHECKED_SEAT, "sysadmin-senior", "claude", "Turtle-Ox", "idle"), tui: "permission", stateSince: Date.now() - 47_000 },
    // A Claude seat with no login, so its sign-in screens can be driven (COI-3678).
    session(LOGIN_SEAT, "scientist", "claude", "Heron-Ox", "idle"),
    { ...session("sysadmin-access-turtle-ox-kt21", "sysadmin-access", "goose", "Turtle-Ox", "failed"), failure: "goose did not start. Exit 4, goose is not on this host's PATH." },
  ];
  private buffers = new Map<string, string>();
  private attached = new Set<string>();
  // Where the signed-out seat is, and the code typed so far. "done" is signed in.
  private login: { stage: LoginStage | "done"; typed: string } = { stage: "method", typed: "" };
  private sizes = new Map<string, [number, number]>();
  private messages: PeerMessage[] = [];
  private asks: Ask[] = [];

  constructor(
    private readonly delayMs = 1200,
    private readonly terminalMode: TerminalMode = "ok",
    withDead = false,
    withNotices = false,
  ) {
    this.canDismissNotice = withNotices;
    if (withNotices) this.sessions = this.sessions.map((each) => (each.id === NOTICE_SEAT ? { ...each, notices: MOCK_NOTICES.map((text) => ({ text, since: Date.now() - 60_000 })), harness: { mode: "bypassPermissions", model: "Opus 5.5", effort: "high" } } : each));
    this.canReopen = withDead;
    this.canDismiss = withDead;
    if (withDead) this.dead = [{ name: "eng-platform-sturdy-imp-ox", ref: "5e1f0a2b", role: "eng-platform", identity: "Sturdy-Imp", seat: "claude", endedAt: Date.now() - 3 * 3600_000 - 300_000 }];
    if (terminalMode === "remote") this.passkey = { enroll: async () => {}, assert: async () => void (this.proven = true) };
    if (terminalMode !== "off") this.terminals = { open: (label) => this.openShell(label), close: (id) => this.endShell(id, null) };
    for (const each of this.sessions) this.buffers.set(each.id, this.drawn(each.id) ?? (scripts[each.role] ?? []).join("\r\n") + PROMPT);
    this.timers.push(setTimeout(() => this.deliverScriptedMessage(), delayMs));
    this.timers.push(setTimeout(() => this.scriptedAsks(), delayMs * 2));
  }

  /** Three seats draw as Claude Code does: at rest, on a permission menu, on a form. */
  private frameFor(each: Pick<Session, "id" | "role">): { transcript: readonly string[]; frame: Frame } | null {
    const transcript = scripts[each.role] ?? [];
    if (each.id === "frontend-eng-imp-dragonfly-dj99") return { transcript, frame: CLAUDE_BOX };
    if (each.id === "eng-platform-beetle-ox-eb64") return { transcript, frame: CLAUDE_DIALOG };
    if (each.id === "sysadmin-senior-turtle-ox-gj84") return { transcript, frame: CLAUDE_MCP_FORM };
    if (each.id === UNCHECKED_SEAT) return { transcript, frame: CLAUDE_UNCHECKED_SCRIPT };
    if (each.id === LOGIN_SEAT) return { transcript: [], frame: this.login.stage === "done" ? CLAUDE_BOX : loginFrame(this.login.stage, this.login.typed) };
    return null;
  }

  private drawn(sessionId: string, rows = 0, cols = 70): string | null {
    const target = this.sessions.find((each) => each.id === sessionId);
    const shape = target && this.frameFor(target);
    return shape ? drawHarness(shape.transcript, shape.frame, rows, cols) : null;
  }

  answer(askId: string, picks: number[], text?: string): void {
    const ask = this.asks.find((each) => each.id === askId);
    if (!ask) return;
    this.asks = this.asks.filter((each) => each.id !== askId);
    const labels = picks.map((pick) => ask.options[pick]?.label ?? text ?? "");
    this.write(ask.session, `\r\n${DIM}● ask_choice answered: ${labels.join(", ")}${RESET}${PROMPT}`);
    this.emit({ type: "asked", id: askId, outcome: "answered", picks, ...(text ? { text } : {}) });
  }

  cancelAsk(askId: string): void {
    const ask = this.asks.find((each) => each.id === askId);
    if (!ask) return;
    this.asks = this.asks.filter((each) => each.id !== askId);
    this.write(ask.session, `\r\n${DIM}● ask_choice cancelled${RESET}${PROMPT}`);
    this.emit({ type: "asked", id: askId, outcome: "cancelled" });
  }

  private scriptedAsks(): void {
    this.asks = [
      {
        id: "ask-sweep",
        session: "scientist-frog-ox-va67",
        header: "Sweep",
        question: "Which routes should the latency sweep cover first?",
        options: [
          { label: "Local Qwen", description: "Fastest to turn around." },
          { label: "Local Llama", description: "The current default." },
          { label: "Hosted frontier", description: "Costs money per run." },
        ],
        allowOther: true,
        multi: true,
      },
      {
        id: "ask-disk",
        session: "sysadmin-senior-turtle-ox-gj84",
        header: "Disk",
        question: "kai-server root disk is at 74.6%. Where should daemon logs go?",
        options: [
          { label: "/var/log on the data volume", description: "Off the root disk." },
          { label: "Keep them on root", description: "No change, revisit at 80%." },
        ],
        allowOther: true,
        multi: false,
      },
    ];
    if (this.media && mockMediaAskOn())
      this.asks.push({
        id: "ask-frame",
        session: MEDIA_SEAT,
        header: "Sticker",
        question: "Which frame goes on the sticker?",
        options: [
          { label: "frame-1.png", description: "The first cut." },
          { label: "frame-2.jpg", description: "The one in the Files tab now." },
          { label: "frame-3.jpg", description: "The last cut." },
        ],
        allowOther: true,
        multi: false,
      });
    for (const ask of this.asks) this.emit({ type: "ask", ask });
    if (this.media && mockMediaAskOn()) this.emit({ type: "media_focus", session: MEDIA_SEAT, id: "demo-2" });
  }

  private readonly drafts = mockDrafts(typeof location === "undefined" ? "" : location.search, (event) => this.emit(event));

  restoreDraft(draftId: string): void {
    const draft = this.drafts.restore(draftId, (id) => this.sessions.some((each) => each.id === id));
    if (draft) this.write(draft.session, draft.text.replaceAll("\n", "\r\n"));
  }

  discardDraft(draftId: string): void {
    this.drafts.discard(draftId);
  }

  seeDraft(draftId: string): void {
    this.drafts.see(draftId);
  }

  private readonly noteBook = mockNotes(typeof location === "undefined" ? "" : location.search);

  dismissNote(noteId: string): void {
    this.emit({ type: "notes", notes: this.noteBook.dismiss(noteId) });
  }

  readonly operatorLogins = mockLogins(typeof location === "undefined" ? "" : location.search, (event) => this.emit(event));

  /** Opt in with `?linear`, so no other mock screen or golden changes. */
  readonly linear: LinearChannel | undefined = (() => {
    const demo = demoLinear(typeof location === "undefined" ? "" : location.search);
    return demo ? mockLinearChannel(demo) : undefined;
  })();

  /** One page with a picture, so a card has something to draw. */
  readonly previews: PreviewChannel = {
    read: async (url) => ({ url, state: "ok", site: "Demo Pages", title: "How a pothos climbs, and why it keeps going", description: "Aerial roots find the wall first. The leaves follow, larger each time they hold on.", image: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAbUlEQVR42u3XMQ0AIAxFQRxhBA9IQhJ6cIGBMnWBcAljB256+WWuHr46Wvhuuy8AAAAAACnAKx893QMAAAAA5ABKDAAAAGAPKDEAAACAPaDEAAAAAPaAEgMAAADYA0oMAAAAYA8oMQAAAMA3gA33m4lphuJSYQAAAABJRU5ErkJggg==" }),
  };

  /** A Claude seat's commands and servers, so `/` has something to list. */
  seatHints(): Promise<SeatHints> {
    return Promise.resolve({
      commands: [{ name: "clear" }, { name: "mcp", arg: "mcp-server", summary: "Manage MCP servers" }, { name: "model" }],
      servers: ["tailnet_coilyco_jev", "tailnet_coilyco_jev_chat", "linear"],
    });
  }

  /** Channels, so `#` has something to list. */
  discordChannels(): Promise<DiscordChannel[]> {
    const channel = (id: string, name: string, server: string) => ({ id, name, server, url: `https://discord.com/channels/demo/${id}` });
    return Promise.resolve([channel("1", "eco-news", "Demo Guild"), channel("2", "eco-trade", "Demo Guild"), channel("3", "general", "Demo Guild"), channel("4", "general", "Second Server")]);
  }

  /** Seats on linked hosts, so `@` shows a list that spans machines. */
  linkedSeats(): Promise<LinkedSeat[]> {
    return Promise.resolve([
      { id: "eng-platform-curious-beetle@build-box", host: "build-box", role: "eng-platform", identity: "Curious Beetle", state: "idle" },
      { id: "sysadmin-senior-spry-turtle@build-box", host: "build-box", role: "sysadmin-senior", identity: "Spry Turtle", state: "busy" },
      { id: "sysadmin-senior-warm-turtle@home-server", host: "home-server", role: "sysadmin-senior", identity: "Warm Turtle", state: "idle" },
    ]);
  }

  subscribe(listener: (event: HostEvent) => void): () => void {
    this.listeners.add(listener);
    listener({ type: "roster", roles: this.roles });
    listener({ type: "sessions", sessions: this.sessions });
    for (const message of this.messages) listener({ type: "message", message });
    for (const ask of this.asks) listener({ type: "ask", ask });
    if (this.terminalMode === "locked") listener({ type: "typing", typing: { allowed: false, reason: "peer_unread" } });
    listener({ type: "features", terminals: this.terminals !== undefined, feedback: true, ...(this.noteBook.on ? { notes: true as const } : {}) });
    if (this.noteBook.on) listener({ type: "notes", notes: this.noteBook.list() });
    listener({ type: "machine_kind", kind: this.kind });
    const stash = this.drafts.current();
    if (stash) listener(stash);
    if (this.pageReply) listener({ type: "artifact", artifact: { id: MOCK_PAGE_ID, session: MOCK_PAGE_SEAT, title: "Pothos wall plan", origin: "treehouse", url: "", html: MOCK_PAGE_HTML, standing: false, waiting: true, seatEnded: false } });
    if (this.media) for (const file of MOCK_FILES) listener({ type: "media", item: { id: file.id, session: MEDIA_SEAT, name: file.name, mime: file.mime, kind: file.kind, size: Math.floor((file.base64.length * 3) / 4) } });
    if (this.terminals && this.terminalMode !== "mute") listener({ type: "terminals", terminals: this.listShells() });
    if (this.canReopen) listener({ type: "dead_seats", seats: this.dead });
    return () => this.listeners.delete(listener);
  }

  attach(sessionId: string): void {
    this.attached.add(sessionId);
    this.emit({ type: "output", sessionId, data: this.buffers.get(sessionId) ?? "" });
  }

  replay(sessionId: string): void {
    this.emit({ type: "output", sessionId, data: this.buffers.get(sessionId) ?? "" });
  }

  detach(sessionId: string): void {
    this.attached.delete(sessionId);
  }

  input(sessionId: string, data: string): void {
    if (this.shells.has(sessionId)) return this.typeIntoShell(sessionId, data);
    if (sessionId === LOGIN_SEAT && this.login.stage !== "done") return this.typeIntoLogin(data);
    // A harness redraws its box in place, so a turn only grows the context.
    if (this.drawn(sessionId) !== null) {
      if (data === "\r") this.addTurn(sessionId);
      return;
    }
    this.write(sessionId, data === "\r" ? PROMPT : data);
    if (data === "\r") this.addTurn(sessionId);
  }

  /** A submitted turn grows the seat's context, as the daemon would read it. */
  private addTurn(sessionId: string): void {
    const target = this.sessions.find((each) => each.id === sessionId);
    if (!target?.context) return;
    const context = { ...target.context, tokens: target.context.tokens + TURN_TOKENS };
    this.sessions = this.sessions.map((each) => (each.id === sessionId ? { ...each, context } : each));
    this.emit({ type: "sessions", sessions: this.sessions });
  }

  /** The three screens Claude Code draws with no login, and what its keys do on each. */
  private typeIntoLogin(data: string): void {
    const state = this.login;
    if (state.stage === "method") {
      if (data === "\r") state.stage = "code";
    } else if (state.stage === "code") {
      if (data === "\x1b") state.stage = "method";
      else if (data === "\r") {
        state.stage = state.typed === MOCK_CODE ? "done" : "error";
        state.typed = "";
      } else state.typed += data;
    } else if (data === "\r") state.stage = "method";
    else if (data === "\x1b") state.stage = "done";
    this.resize(LOGIN_SEAT, ...(this.sizes.get(LOGIN_SEAT) ?? [24, 70]));
  }

  resize(sessionId: string, rows: number, cols: number): void {
    this.sizes.set(sessionId, [rows, cols]);
    const redraw = this.drawn(sessionId, rows, cols);
    if (redraw === null) return;
    this.buffers.set(sessionId, redraw);
    if (this.attached.has(sessionId)) this.emit({ type: "output", sessionId, data: redraw });
  }

  // A role whose scripted launch failed fails once more on its first retry, then starts.
  private readonly retried = new Set<string>();

  launch(role: string, seat: string): void {
    const failed = this.sessions.find((each) => each.role === role && each.state === "failed");
    if (failed) {
      this.emit({ type: "launch", role, state: "starting", text: `Opening ${role} on ${seat}. Its window opens on the host.` });
      setTimeout(() => {
        if (this.retried.has(role)) return this.start(role, seat);
        this.retried.add(role);
        const why = `${seat} did not start again. Exit 4, ${seat} is not on this host's PATH.`;
        this.sessions = this.sessions.map((each) => (each === failed ? { ...each, failure: why } : each));
        this.emit({ type: "launch", role, state: "failed", text: why });
        this.emit({ type: "sessions", sessions: this.sessions });
      }, 900);
      return;
    }
    this.start(role, seat);
  }

  private start(role: string, seat: string): void {
    const identity = this.roles.find((candidate) => candidate.slug === role)?.identity ?? role;
    const code = `${seat.slice(0, 2)}${String(this.sessions.length).padStart(2, "0")}`;
    const id = `${role}-${identity.toLowerCase()}-${code}`;
    // Like the daemon, a launch opens another instance beside any that are running.
    this.sessions = [...this.sessions.filter((each) => !(each.role === role && each.state === "failed")), session(id, role, seat, identity, "idle")];
    this.buffers.set(id, `${DIM}${seat} started for ${identity}${RESET}${PROMPT}`);
    this.emit({ type: "launch", role, state: "started", text: `${role} launched on the mock host.` });
    this.emit({ type: "sessions", sessions: this.sessions });
  }

  // Like the daemon, a dismissed warning leaves the seat's view on the next push.
  dismissNotice(sessionId: string, notice: string): void {
    const seat = this.sessions.find((each) => each.id === sessionId);
    if (!seat?.notices?.some((each) => each.text === notice)) {
      this.emit({ type: "notice_dismiss_refused", session: sessionId, notice, text: "Not dismissed. That warning is no longer open." });
      return;
    }
    const left = seat.notices.filter((each) => each.text !== notice);
    this.sessions = this.sessions.map((each) => (each === seat ? { ...each, notices: left.length ? left : undefined } : each));
    this.emit({ type: "sessions", sessions: this.sessions });
    this.emit({ type: "notice_dismissed", session: sessionId, notice });
  }

  // Like the daemon, a dismiss takes the seat off the dead list and resumes nothing.
  dismissSeat(session: string, ref: string): void {
    const seat = this.dead.find((each) => each.name === session && each.ref === ref);
    if (!seat) {
      this.emit({ type: "seat_dismiss_refused", session, text: `Not closed. ${session} has no dead record.` });
      return;
    }
    this.dead = this.dead.filter((each) => each !== seat);
    this.emit({ type: "dead_seats", seats: this.dead });
    this.emit({ type: "seat_dismissed", session });
  }

  // Like the daemon, a reopen takes the seat off the dead list and opens its role again.
  reopenSeat(session: string, ref: string): void {
    const seat = this.dead.find((each) => each.name === session && each.ref === ref);
    if (!seat) {
      this.emit({ type: "seat_reopen_refused", session, text: `Not reopened. ${session} has no recorded seat to resume.` });
      return;
    }
    this.dead = this.dead.filter((each) => each !== seat);
    this.emit({ type: "dead_seats", seats: this.dead });
    this.emit({ type: "seat_reopened", session, role: seat.role });
    this.launch(seat.role, seat.seat);
  }

  closeSeat(session: string): void {
    this.sessions = this.sessions.filter((each) => each.id !== session);
    this.emit({ type: "seat_closed", session });
    this.emit({ type: "sessions", sessions: this.sessions });
  }

  close(): void {
    this.timers.forEach(clearTimeout);
    this.listeners.clear();
  }

  private listShells(): ListedTerminal[] {
    return [...this.shells].map(([id, { label }]) => ({ id, label }));
  }

  private openShell(label: string): void {
    if (this.terminalMode === "silent") return;
    this.timers.push(
      setTimeout(() => {
        if (this.terminalMode === "refuse") {
          this.emit({ type: "terminal_refused", label, text: "The mock host has no login shell to start." });
          return;
        }
        // The real daemon wants a fresh passkey assertion from a remote one (COI-6224).
        if (this.terminalMode === "remote" && !this.proven) {
          this.emit({ type: "terminal_refused", label, text: terminalRefusal("remote_terminal", undefined), unlock: true });
          return;
        }
        const id = `terminal-${++this.nextShell}`;
        this.shells.set(id, { label, line: "" });
        this.buffers.set(id, `${DIM}mock shell, nothing real runs here${RESET}\r\n${SHELL_PROMPT}`);
        if (this.terminalMode === "early") {
          this.emit({ type: "terminal_opened", label, id });
          this.timers.push(setTimeout(() => this.emit({ type: "terminals", terminals: this.listShells() }), 100));
          return;
        }
        this.emit({ type: "terminals", terminals: this.listShells() });
        this.emit({ type: "terminal_opened", label, id });
      }, 250),
    );
  }

  /** A null `code` is a close from a screen: the terminal vanishes with no exit. */
  private endShell(id: string, code: number | null): void {
    if (!this.shells.delete(id)) return;
    this.buffers.delete(id);
    this.attached.delete(id);
    this.emit({ type: "terminals", terminals: this.listShells() });
    if (code !== null) this.emit({ type: "terminal_exit", id, code });
  }

  private typeIntoShell(id: string, data: string): void {
    const shell = this.shells.get(id);
    if (!shell) return;
    for (const char of data) {
      if (char === "\r") {
        const step: ShellStep = runShellLine(shell.line);
        shell.line = "";
        this.write(id, `\r\n${step.output}${step.exit === undefined ? SHELL_PROMPT : ""}`);
        if (step.exit !== undefined) this.endShell(id, step.exit);
        if (!this.shells.has(id)) return;
      } else if (char === "\x7f") {
        if (shell.line) {
          shell.line = shell.line.slice(0, -1);
          this.write(id, "\b \b");
        }
      } else if (char >= " " && char !== "\x1b") {
        shell.line += char;
        this.write(id, char);
      }
    }
  }

  private deliverScriptedMessage(): void {
    const message: PeerMessage = {
      id: "m-roster",
      from: { role: "frontend-eng", identity: "Imp-Dragonfly" },
      target: "eng-platform",
      session: "eng-platform-beetle-ox-gd85",
      state: "delivered",
      reason: null,
    };
    this.messages = [message];
    this.write("eng-platform-beetle-ox-gd85", `\r\n${envelope(message.from)} Can the roster ride the socket, not treectl --list --json?${PROMPT}`);
    this.emit({ type: "message", message });
    this.timers.push(
      setTimeout(() => {
        const reply: PeerMessage = {
          id: "m-roster-reply",
          from: { role: "eng-platform", identity: "Beetle-Ox" },
          target: "frontend-eng",
          session: "frontend-eng-imp-dragonfly-dj99",
          state: "queued",
          reason: "Imp-Dragonfly is mid-turn",
        };
        this.messages = [...this.messages, reply];
        this.emit({ type: "message", message: reply });
      }, this.delayMs),
    );
  }

  private write(sessionId: string, data: string): void {
    this.buffers.set(sessionId, (this.buffers.get(sessionId) ?? "") + data);
    if (this.attached.has(sessionId)) this.emit({ type: "output", sessionId, data });
  }

  private emit(event: HostEvent): void {
    for (const listener of this.listeners) listener(event);
  }
}
