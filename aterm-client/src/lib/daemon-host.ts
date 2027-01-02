// aterm.daemon.v1 over the daemon's loopback websocket. The frame reference is
// the Wire contract section of the aterm daemon page in coilyco/agentic-os.
import { widgetsReadUrl } from "./home-widgets";
import { COMPOSE_FEATURE, INPUT_ID_FEATURE, newSendId } from "./compose";
import { CONN_LOG_FEATURE, closeAs, onShown, recordClose, recordConn, takeConnLog, trackSocket } from "./conn-log";
import { quietSince } from "./age";
import { unlockClientKind } from "./open-external";
import { toUsageLimit } from "./usage-limit";
import { sameSize, ScreenTails, type Run } from "./screen-tail";
import { toActivity } from "./seat-activity";
import { toHarness, toNotices } from "./harness-state";
import { toTimers } from "./seat-timers";
import { backoffDelay, differentBuild } from "./backoff";
import { safely } from "./pane-watch";
import { decodeLinks, decodePatterns, type LinkChannel } from "./link-refs";
import { parseFrom } from "./messages";
import type { ToolResult, View, ViewCsp } from "./mcp-apps";
import type { SeatHints } from "./slash";
import { FeedbackRefused, feedbackRefusal } from "./feedback";
import { fileRefusal, IMAGE_UPLOAD_MAX_BYTES, imageRefusal } from "./images";
import { CANCELLED, type Source } from "./attach";
import { ImageReadRefused, sniffType } from "./sent-images";
import { decodePreview, type PreviewChannel } from "./link-preview";
import { decodeListing, decodeMoved, decodePosted, decodeRead, LINEAR_REASONS, LINEAR_RECORDS_FEATURE, LINEAR_WRITE_FEATURE, LinearRefused, refusalWords, type LinearChannel } from "./linear";
import { CHUNK_BYTES, decodeMedia, mediaRefusal } from "./media";
import type { ApprovalChannel, Ask, AskOutcome, BrowserChannel, ContextReading, DeadSeat, DeviceKeyChannel, DiscordChannel, FeedbackChannel, FileChannel, HostConnection, HostEvent, HostNode, ImageChannel, LastReplyChannel, LinkedSeat, MachineKindChannel, MediaChannel, MessageState, OperatorLoginChannel, PageDecision, PasskeyChannel, PeerMessage, PushChannel, PushStatus, PushTestResult, ReplyReceipt, Session, TerminalChannel, TranscriptChannel, TuiState, ViewChannel } from "./protocol";
import { decodeFile, decodeRepos, isSeatFileRefusal, SEAT_FILES_FEATURE, SeatFileRefused, type SeatFileChannel } from "./seat-files";
import { decodeEverySeat, decodeReply, decodeSearch, REFUSALS, TranscriptRefused } from "./transcript";
import { parseRoster } from "./roster";
import type { BrowserState, Driver, FrameMetadata, InputKind, SharedBrowser } from "./screencast";
import { inAndroidApp } from "./open-external";
import { deviceWords } from "./device-words";
import { bridge, DeviceKeyError, type Invoke, enrollKey, keyStatus, KEY_CODE_SPENT, mayEnroll, signChallenge, signApproval, biometricNotice } from "./device-key";
import { CODE_SPENT, createCredential, getCredential, passkeySupport, PasskeyError } from "./passkey";
import { parseApprovals, pickSigner } from "./approvals";
import { parseOperatorLogins } from "./operator-logins";
import { RESUME_ENDED_REASON, RESUME_FEATURE, ResumeEndedError, resumeProof } from "./resume";
import type { ProofStore } from "./resume-store";
import { keepStanding, parseTyping, Refusal, refusalOf, typingNotice, type Typing } from "./typing";
import { parseMachineKind, type MachineKind } from "./machine-kind";
import { PageStoreRefused } from "./page-bridge";
import { pinsFrom, type Pins } from "./pins";
import { decodeNotes } from "./notes";
import { decodeDrafts } from "./stash";
import { decodeWidgets } from "./widgets";
import type { Notify, PageStoreChannel, PageStoreEntry, PageViewChannel } from "./protocol";
import { DIRECT_REDIALS } from "./direct-path";

export const FORMAT = "aterm.daemon.v1";

/** How a brokered link gets its channel and unlock (references/treehouse-broker.md) */
export interface Brokered {
  /** A fresh one-use channel URL. Asked for on every dial, since a ticket opens once. */
  dial(): Promise<string>;
  /** A single-use unlock token for this daemon and nonce, asked for just before use. */
  unlock(daemonId: string, nonce: string): Promise<string>;
}

/** `welcome.features` names this on a channel the broker opened, which starts locked. */
const UNLOCK_FEATURE = "unlock-token";
/** The daemon spends a nonce on the fifth refusal, so move to a new channel first. */
const UNLOCK_RETRIES = 3;
// A link must hold this long before the redial waits start over, so one that welcomes
// and drops again keeps growing them. Each welcome costs accounts an unlock.
const STABLE_LINK_MS = 30_000;
/** Tests that drop a link on purpose set stableLinkMs to 0, so each redial is a first. */
export const redialTuning = { stableLinkMs: STABLE_LINK_MS };
const SESSION_OVER = "Your sign-in ended. Sign in again to reconnect.";
const MACHINE_GONE = "This machine is no longer on your account.";
const MACHINE_OFFLINE = "This machine is offline. It is not connected to the broker.";

/** Why a ticket could not be had, and whether waiting would help. One shape for both. */
function dialFailure(error: unknown, answered: boolean): { reason: string; final: boolean } {
  const code = (error as { code?: unknown } | null)?.code;
  if (code === "unauthorized") return { reason: SESSION_OVER, final: true };
  if (code === "not_found") return { reason: MACHINE_GONE, final: true };
  const reason = code === "daemon_offline" ? MACHINE_OFFLINE : error instanceof Error ? error.message : "The connection failed.";
  return { reason, final: !answered };
}
export const LOOPBACK_DAEMON = "ws://127.0.0.1:7419";
// A sleeping tailnet path can hold a dial open for minutes. Give up on it sooner.
const DIAL_TIMEOUT_MS = 10000;
// A link that carries nothing back is dead, whatever the socket says: a slept phone
// leaves a socket open that never closes (COI-3352). Any frame counts.
const PROBE_REPLY_MS = 8000;
// A return to the page replaces a dial that has been out this long, and spares a dial
// that only just left, so a burst of focus events does not redial in a loop.
const WAKE_REDIAL_AFTER_MS = 1500;
/** Input ids kept so an error naming one can be told from any other. */
const INPUT_IDS_KEPT = 64;
/** Compose ids kept for the same reason, with the send each one carried. */
const COMPOSE_IDS_KEPT = 64;
// A send asks the link right after, so a silent drop shows in seconds.
const CONFIRM_AFTER_MS = 400;
const NOT_SENT_CLOSED = "Not sent. The connection to the host closed, and it is reconnecting.";
const PTY_SIZE_FEATURE = "pty-size";
const NO_PLUGIN = "This app has no way to hold a key on this device.";
const noKeyYet = (): string => `This ${deviceWords().device} has no key yet. Set one up with a code first.`;
const UNLOCK_PROMPT = "Unlock Treehouse to type";
const approvePrompt = (approve: boolean): string => `${approve ? "Approve" : "Deny"} with ${deviceWords().biometric}`;
const NO_SIGNER = "This device has no key that can answer. Answer from the Treehouse app, or from a browser with your passkey.";
// How long a resumed unlock waits for its typing frame before it stops saying "resuming".
const RESUME_SETTLE_MS = 2000;
const KEY_SET_UP = "Your key is set up, so the Unlock button will work.";
const KEY_UNKNOWN_REASON = "device_key_unknown";
const keyUnknown = (): string => `This host does not know this ${deviceWords().device}'s key. Set one up again with a new code.`;

/** A queued attach with a box says it pans, once the welcome lists pty-size. */
function withScales(line: string): string {
  const frame = JSON.parse(line) as { type?: string; rows?: number };
  return frame.type === "attach" && frame.rows !== undefined ? JSON.stringify({ ...frame, scales: true }) : line;
}

// The dev server reaches the local daemon. A build is served by the daemon
// itself, so it dials the origin it came from.
export function daemonUrl(page: Pick<Location, "protocol" | "host">, dev: boolean, override?: string): string {
  if (override) return override;
  if (dev || page.protocol === "file:") return LOOPBACK_DAEMON;
  return `${page.protocol === "https:" ? "wss" : "ws"}://${page.host}/`;
}

/** The daemon's machine by name, or "this Mac" when it is the machine you are on. */
export function hostLabel(page: Pick<Location, "hostname">, dev: boolean): string {
  const name = page.hostname;
  if (dev || !name || name === "localhost" || name === "127.0.0.1" || name === "[::1]") return "this Mac";
  return name.split(".")[0] ?? name;
}

export const DEFAULT_DAEMON_URL =
  typeof location === "undefined" ? LOOPBACK_DAEMON : daemonUrl(location, import.meta.env.DEV, import.meta.env.VITE_ATERM_DAEMON_WS);

interface SessionView {
  name: string;
  /** When this run of the seat began, which tells a restarted seat from the same one. */
  started?: string;
  pid?: number;
  role: string;
  identity: string;
  seat: string;
  ready: boolean;
  bracketed_paste: boolean;
  operator_drafting?: boolean;
  /** Sent by a daemon older than COI-4182, which has no operator_drafting. */
  kai_drafting?: boolean;
  pending: number;
  degraded?: string[];
  context?: { tokens: number; window?: number; source: string };
  notices?: { text: string; since: string }[];
  harness?: { mode?: string; model?: string; effort?: string };
  timers?: { id?: string; due?: string; note?: string }[];
  /** Set while its last turn stopped on its plan's usage limit (RFC 3339 reset). */
  limit?: { until?: string; over?: boolean };
  auto_resume?: boolean;
  last_reply?: string;
  /** When that reply ended (RFC 3339). */
  last_reply_at?: string;
  /** Seconds since the seat last wrote, as of the frame. */
  quiet_seconds?: number;
  state_seconds?: number;
  state?: string;
  tui?: string;
  ref?: string;
  origin?: string;
  pinned?: boolean;
  background?: number;
  /** The seat's own line about what it is doing, and when (RFC 3339). */
  activity?: string;
  activity_at?: string;
}

// A plain shell as the daemon lists it (COI-2498). `label` is whatever the opener sent
// on the spawn (COI-2535), absent from a daemon without the `terminal-label` feature.
interface TerminalView {
  name: string;
  label?: string;
}

// One `dead` entry beside a sessions frame. See references/dead-seats.md.
interface DeadSeatView {
  name: string;
  ref: string;
  role: string;
  identity?: string;
  seat: string;
  ended: string;
}

/** The dead seats a sessions frame carries, absent meaning none. */
export function toDeadSeats(views: DeadSeatView[] | undefined): DeadSeat[] {
  return (views ?? []).map((view) => ({ name: view.name, ref: view.ref, role: view.role, identity: view.identity ?? view.name, seat: view.seat, endedAt: Date.parse(view.ended) || 0 }));
}

interface MessageView {
  id: string;
  from: string;
  target: string;
  session?: string;
  state: MessageState;
  reason?: string;
  text?: string;
  text_cut?: boolean;
}

// ask_choice as the daemon sends it.
interface AskView {
  id: string;
  session: string;
  from?: string;
  header?: string;
  question: string;
  options: { label: string; description?: string; preview?: string; recommended?: boolean }[];
  position?: number;
  total?: number;
  allow_other?: boolean;
  multi?: boolean;
  relay?: boolean;
  card_seat?: string;
}

export function toAsk(view: AskView): Ask {
  return {
    id: view.id,
    session: view.session,
    header: view.header ?? "",
    question: view.question,
    options: view.options.map((option) => ({ label: option.label, description: option.description ?? "", ...(option.preview ? { preview: option.preview } : {}), ...(option.recommended ? { recommended: true } : {}) })),
    ...(view.position && view.total ? { position: view.position, total: view.total } : {}),
    allowOther: view.allow_other ?? false,
    multi: view.multi ?? false,
    ...(view.relay ? { relay: true } : {}),
    ...(view.card_seat ? { cardSeat: view.card_seat } : {}),
  };
}

interface Frame {
  type: string;
  /** The reply to `link_preview` (COI-4809), decoded before use. */
  preview?: unknown;
  /** Every `linear_*` reply nests under this, as `link_preview` does under `preview`. */
  linear?: unknown;
  /** The reply to `discord_channels` (COI-4811). */
  channels?: DiscordChannel[];
  /** The reply to `seat_hints` (COI-3457). */
  hints?: SeatHints | null;
  /** The reply to `page_find` (COI-5509). */
  held?: boolean;
  /** Beside `held`: this daemon hosted the page and it was removed (COI-5636). */
  gone?: boolean;
  /** On a welcome from an enrolled daemon: its Treehouse identity (COI-4802). */
  daemon_id?: string;
  /** The daemon's machine, on a welcome, and whether a container holds it (COI-5053). */
  node?: unknown;
  contained?: unknown;
  /** The linked hosts' seats, on a `list` that set `mesh`. `to` is `name@host`. */
  remote?: { to: string; host: string; role: string; identity: string; state?: string }[];
  id?: string;
  format?: string;
  /** The daemon's build, on its welcome. */
  version?: string;
  session?: string;
  data?: string;
  /** The absolute file an `image_uploaded` names. */
  path?: string;
  /** The token `feedback_image_saved` names, and the record `feedback_saved` names. */
  image?: string;
  record?: string;
  /** A coordinator seat's ping, on the sessions channel. */
  notify?: WireNotify;
  /** On a `notify_log`, every kept ping newest first, and the ids cleared. */
  pings?: WireNotify[];
  seen?: string[];
  /** On a `notify`, a kept notice sent again to a client that was away. */
  replay?: boolean;
  /** On a `notice_seen`, every notice still unseen. */
  unseen?: { id?: string }[];
  /** A welcome's ref patterns, and the answers to a `link_resolve` request. */
  link_patterns?: unknown;
  links?: unknown;
  /** Answers a `last_reply` request. */
  reply?: { session?: string; text?: string; truncated?: boolean; at?: string };
  /** Answers a `transcript` request. See the transcript reference. */
  items?: unknown;
  cursor?: string;
  more?: boolean;
  reader?: string;
  updated_at?: string;
  /** Answers a `transcript_search` request (COI-3797). */
  matches?: unknown;
  total?: number;
  query?: string;
  seats?: unknown;
  /** A shared file's descriptor on `media`, and the chunk's place on `media_data`. */
  media?: unknown;
  media_id?: string;
  /** On a live `media` push, the seat asked for the item to be focused (COI-3895). */
  focus?: boolean;
  offset?: number;
  size?: number;
  eof?: boolean;
  /** Names a partial file on `file_uploaded`, and the welcome's cap for one. */
  upload_id?: string;
  file_max_bytes?: unknown;
  file_budget_bytes?: unknown;
  sessions?: SessionView[];
  /** Seats that ended, by name, on a `sessions_delta` (COI-3992). */
  removed?: string[];
  message?: MessageView;
  send_id?: string;
  roster?: unknown;
  role?: string;
  seat?: string;
  code?: number;
  error?: string;
  ask?: AskView;
  terminals?: TerminalView[];
  dead?: DeadSeatView[];
  pins?: unknown;
  widgets?: unknown;
  ask_id?: string;
  secret_ask?: { id: string; session: string; from?: string; path: string; note?: string; asked?: string };
  picks?: number[];
  state?: string;
  typing?: unknown;
  reason?: unknown;
  features?: string[];
  /** This host's kind, on a welcome, a set's reply, and a push with no id. */
  host_kind?: unknown;
  /** This host's weight for a seat started with no host, on a welcome (COI-4101). */
  placement?: unknown;
  /** The most live seats this host runs, on a welcome, absent for none (COI-4110). */
  seat_limit?: unknown;
  device_key_domain?: unknown;
  /** On a brokered welcome only: which daemon this is and the channel's nonce. */
  unlock?: { daemon_id?: string; nonce?: string };
  challenge?: string;
  /** A sudo approval's approve challenge. `challenge` is its deny one (COI-6535). */
  approve_challenge?: string;
  rows?: number;
  cols?: number;
  label?: string;
  /** A staged command, and the seat's note on it. */
  body?: string;
  text?: string;
  driver?: string;
  url?: string;
  title?: string;
  holder?: string;
  tab?: number;
  tabs?: number;
  /** A browser_state's: the page shows a Cloudflare check (COI-3803). */
  cloudflare_check?: boolean;
  /** A browser_state's: the page left the daemon's probe unanswered (COI-3825). */
  stalled?: boolean;
  client?: string;
  seq?: number;
  metadata?: Record<string, number>;
  view?: ViewFrame;
  view_id?: string;
  artifact?: { id: string; origin?: string; title?: string; url?: string; html?: string; standing?: boolean; waiting?: boolean; seat_ended?: boolean; store_rev?: number; updated_at?: string; ended_at?: string };
  artifact_id?: string;
  rev?: number;
  entries?: unknown;
  full?: boolean;
  retry_after?: number;
  /** A page_replied's: 1 when a live seat was typed to. */
  delivered?: number;
  /** A page_viewed's count, time and whether it counted. A page_views's table. */
  views?: number;
  last_viewed?: string;
  counted?: boolean;
  page_views?: Record<string, { views: number; last_viewed?: string }>;
  waiting?: boolean;
  seat_ended?: boolean;
  ended_at?: string;
  /** `page_dismissals`, the daemon's whole set (COI-4804). */
  dismissals?: unknown;
  /** `notes`, the daemon's whole set of notes, newest first (COI-5213). */
  notes?: unknown;
  /** `drafts`, the daemon's whole stash, newest first (COI-5489). */
  drafts?: unknown;
  /** A `note_dismiss`'s target. */
  note_id?: string;
  tool_result?: ToolResult;
  cancelled?: string;
  result?: unknown;
  options?: unknown;
  /** The pending guarded actions, on an `approvals` reply (COI-3960). */
  approvals?: unknown;
  /** Each provider's live or last login, on a `logins` reply or push. */
  logins?: unknown;
  resume?: string;
  expires_in?: number;
  /** The VAPID public key on a `push_key` reply. */
  key?: string;
  /** The reply to `push_status` (COI-6554). */
  push_status?: { web_push?: boolean; subscriptions?: number; last_ok?: string; broker?: string; question_text?: boolean };
  /** A `push_tested` reply: the broker leg, and the Web Push leg's state and counts. */
  broker?: string;
  push_leg?: { state?: string; tried?: number; accepted?: number };
}

interface ViewFrame {
  id: string;
  server: string;
  tool: string;
  resource_uri: string;
  html: string;
  csp?: { connect_domains?: string[]; resource_domains?: string[]; frame_domains?: string[]; base_uri_domains?: string[] };
  prefers_border?: boolean;
  tool_input?: Record<string, unknown>;
}

/** `welcome.features` names this when the daemon streams a session's browser. */
export const BROWSER_FEATURE = "browser";
export const BROWSER_CLOSE_FEATURE = "browser-close";

/** `welcome.features` names this when the daemon has a VAPID key and answers `push_*`. */
export const PUSH_FEATURE = "web-push";

/** `welcome.features` names this when the daemon answers `push_status` and `push_test`,
 * whether or not it holds a push key (COI-6554). */
export const PUSH_STATUS_FEATURE = "push-status";

/** `welcome.features` names this when the daemon keeps notes (COI-5213). */
export const NOTES_FEATURE = "notes";
export const NOTICE_LOG_FEATURE = "notify_replay";
/** The daemon lists every kept ping on request, for the Notifications page (COI-6416). */
export const NOTIFY_LOG_FEATURE = "notify_log";

interface WireNotify { id?: string; session?: string; role?: string; identity?: string; title?: string; body?: string; at?: string; page?: string; needs?: boolean; deadline?: string; link?: string; quiet?: boolean }

/** The ping a frame names, or null when it lacks what a row needs. */
function notifyOf(note: WireNotify | undefined): Notify | null {
  if (!note?.id || !note.session || !note.title) return null;
  return { id: note.id, session: note.session, role: note.role ?? "", identity: note.identity ?? "", title: note.title, body: note.body ?? "", at: Date.parse(note.at ?? "") || Date.now(), ...(note.page ? { page: note.page } : {}), ...(note.quiet === true ? { quiet: true as const } : {}), ...askOf(note) };
}

/** What a ping asks of Kai, when the daemon says (COI-6416). Saying nothing is FYI. */
function askOf(note: { needs?: boolean; deadline?: string; link?: string }): Pick<Notify, "needs" | "deadline" | "link"> {
  const deadline = Date.parse(note.deadline ?? "");
  return {
    ...(note.needs === true ? { needs: true as const } : {}),
    ...(note.needs === true && deadline ? { deadline } : {}),
    ...(typeof note.link === "string" && /^https:\/\//.test(note.link) ? { link: note.link } : {}),
  };
}
/** `welcome.features` names this when the daemon stashes unsent drafts (COI-5489). */
export const DRAFT_STASH_FEATURE = "draft-stash";

/** Replies that unlock a connection. Each names the next resume proof (COI-3305). */
const UNLOCKED_REPLIES = new Set(["passkey_enrolled", "passkey_asserted", "device_asserted", "resumed"]);

/** The daemon keeps a `label` on a terminal spawn and lists it back. */
const TERMINAL_LABEL_FEATURE = "terminal-label";

/** `welcome.features` names this when the daemon sends a seat's `open_url` (COI-3258). */
const OPEN_URL_FEATURE = "open-url";

/** `welcome.features` names this when the daemon answers `feedback` (COI-3345). */
const FEEDBACK_FEATURE = "feedback";
const APPROVAL_FEATURE = "approval";
/** The daemon runs the AWS and gcloud logins and answers `logins` (COI-4701). */
const OPERATOR_LOGIN_FEATURE = "operator-login";
const PING_FEATURE = "ping";
const AUTO_RESUME_FEATURE = "auto-resume";
/** The daemon holds a staged screenshot ten minutes. The client trusts it for nine. */
const FEEDBACK_TOKEN_MS = 9 * 60 * 1000;
/** `welcome.features` names this when the daemon answers `image_upload` (COI-3239). */
const IMAGE_UPLOAD_FEATURE = "image-upload";
/** And this when it answers `image_thumb`, a sent image read back (COI-3800). */
const IMAGE_THUMB_FEATURE = "image-thumb";
/** `welcome.features` names this when the daemon takes any file in pieces (COI-4928). */
const FILE_UPLOAD_FEATURE = "file-upload";
/** Raw bytes a piece, the most the daemon's contract takes in one frame. */
export const FILE_CHUNK_BYTES = 1_000_000;

/** `welcome.features` names this on a durable host that keeps page stores (COI-3759). */
export const PAGE_STORE_FEATURE = "page-store";
/** And this when it takes a `page_reply`, the reply box on a hosted page (COI-4786). */
const PAGE_REPLY_FEATURE = "page-reply";
/** And this when it types a published page reply into its publisher (COI-5274). */
const PUBLISHED_REPLY_FEATURE = "published-reply";
/** And this when it counts a person opening a page (COI-5679). */
const PAGE_VIEWS_FEATURE = "page-views";

const STORE_WORDS: Record<string, string> = {
  locked: "This device is locked, so the answer was not saved. Unlock it, then answer again.",
  no_artifact: "The page is gone from its machine.",
  bad_key: "The page asked for a key the store does not take.",
  too_large: "That answer is over 64 KiB, so it was not saved.",
  store_full: "This page's store is full: 256 keys or 1 MiB.",
  store_conflict: "Someone else answered first.",
  rate_limited: "The page saved too fast. Wait a moment.",
  not_durable: "This machine keeps no answers for pages.",
  not_published_here: "This machine does not know which seat published this page, so the reply was not sent.",
  session_descendant: "A seat writes answers with write_page_store, not through a page.",
};

function pageStoreWords(frame: Frame): string {
  return (typeof frame.reason === "string" && STORE_WORDS[frame.reason]) || frame.error || "The machine did not save the answer.";
}

/** Entries as the store sends them, dropping any that are malformed. */
function storeEntries(raw: unknown): PageStoreEntry[] {
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((item) => {
    const entry = item as Record<string, unknown>;
    if (!entry || typeof entry.key !== "string" || typeof entry.rev !== "number") return [];
    return [{ key: entry.key, value: entry.value ?? null, rev: entry.rev, updatedAt: String(entry.updated_at ?? ""), by: entry.by === "seat" ? "seat" : "person" } as PageStoreEntry];
  });
}

/** `welcome.features` names this when the daemon reports and sets `host_kind`. */
const HOST_KIND_FEATURE = "host-kind";

/** CDP's ScreencastFrameMetadata as the daemon sends it, in snake_case. */
export function toFrameMetadata(raw: Record<string, number> | undefined): FrameMetadata {
  return {
    deviceWidth: raw?.device_width ?? 0,
    deviceHeight: raw?.device_height ?? 0,
    offsetTop: raw?.offset_top ?? 0,
    pageScaleFactor: raw?.page_scale_factor ?? 1,
  };
}

const BROWSER_STATES: BrowserState[] = ["none", "live", "closed"];

/** A `browser_state` over what the client already holds, which keeps the last frame. */
export function toBrowserState(frame: Frame, previous: SharedBrowser | undefined): SharedBrowser {
  const state = BROWSER_STATES.find((each) => each === frame.state) ?? "none";
  const driver: Driver = frame.driver === "person" ? "person" : "agent";
  return {
    session: frame.session ?? "",
    state,
    driver,
    url: frame.url ?? "",
    title: frame.title ?? "",
    // Only the daemon knows each connection's name, and it sends this one's as `client`.
    heldHere: driver === "person" && !!frame.holder && frame.holder === frame.client,
    ...(frame.holder ? { holder: frame.holder } : {}),
    ...(typeof frame.reason === "string" && frame.reason ? { reason: frame.reason } : {}),
    ...(frame.tab && frame.tabs ? { tab: frame.tab, tabs: frame.tabs } : {}),
    ...(frame.cloudflare_check === true ? { cloudflareCheck: true } : {}),
    ...(frame.stalled === true ? { stalled: true } : {}),
    ...(previous?.frame ? { frame: previous.frame } : {}),
  };
}

/** A `browser_frame` drawn onto the browser it belongs to. Null before any state. */
export function withBrowserFrame(previous: SharedBrowser | undefined, frame: Frame, at: number): SharedBrowser | null {
  if (!previous || !frame.data) return null;
  // The paint time in epoch seconds, which a replay keeps. A seed frame has none.
  const painted = frame.metadata?.timestamp ?? 0;
  return { ...previous, frame: { src: `data:image/jpeg;base64,${frame.data}`, metadata: toFrameMetadata(frame.metadata), at, seq: frame.seq ?? 0, ...(painted > 0 ? { paintedAt: painted * 1000 } : {}) } };
}

/** A `view` frame as the client holds it. The result comes later, in `view_update`. */
export function toView(session: string, view: ViewFrame): View {
  const csp: ViewCsp = {};
  if (view.csp?.connect_domains) csp.connectDomains = view.csp.connect_domains;
  if (view.csp?.resource_domains) csp.resourceDomains = view.csp.resource_domains;
  if (view.csp?.frame_domains) csp.frameDomains = view.csp.frame_domains;
  if (view.csp?.base_uri_domains) csp.baseUriDomains = view.csp.base_uri_domains;
  return {
    id: view.id,
    session,
    server: view.server,
    tool: view.tool,
    resourceUri: view.resource_uri,
    html: view.html,
    toolInput: view.tool_input ?? {},
    ...(view.csp ? { csp } : {}),
    ...(view.prefers_border === undefined ? {} : { prefersBorder: view.prefers_border }),
  };
}

/** Output this recent means the seat is busy. A working agent redraws constantly. */
export const BUSY_WINDOW_MS = 1500;
/** Echo, replay, and redraw this client caused are not the agent working. */
const SELF_WINDOW_MS = 800;
/** How often the seats are listed again while the page shows, to refresh quiet times. */
const REFRESH_MS = 20_000;

const SCREEN_STATES = ["starting", "busy", "idle", "prompt"];
const TUI_STATES: readonly string[] = ["starting", "idle", "busy", "choice", "permission", "mcp_menu", "resume_picker", "login", "update_prompt", "unknown"];

export function toSession(view: SessionView, busy = false, quiet?: number, receivedAt?: number): Session {
  const activity = toActivity(view.activity, view.activity_at);
  return {
    id: view.name,
    role: view.role,
    // A host may name neither, so the session's name stands in, as for ended (COI-4376).
    identity: view.identity || view.name,
    seat: view.seat ?? "",
    state: view.ready && !busy ? "idle" : "working",
    pending: view.pending,
    drafting: view.operator_drafting ?? view.kai_drafting ?? false,
    paste: view.bracketed_paste,
    degraded: view.degraded ?? [],
    ...(view.ready ? {} : { starting: true }),
    ...(SCREEN_STATES.includes(view.state as never) ? { screen: view.state as NonNullable<Session["screen"]> } : {}),
    ...(view.tui !== undefined && TUI_STATES.includes(view.tui) ? { tui: view.tui as TuiState } : {}),
    ...(typeof view.background === "number" ? { background: view.background } : {}),
    ...(view.ref ? { ref: view.ref } : {}),
    ...(typeof view.pinned === "boolean" ? { pinned: view.pinned } : {}),
    ...(view.origin === "window" || view.origin === "headless" ? { origin: view.origin } : {}),
    ...(view.context ? { context: toContext(view.context) } : {}),
    ...(Array.isArray(view.notices) && view.notices.length ? { notices: toNotices(view.notices) } : {}),
    ...(view.harness ? { harness: toHarness(view.harness) } : {}),
    ...(view.timers ? { timers: toTimers(view.timers) } : {}),
    ...(view.limit ? { limit: toUsageLimit(view.limit) } : {}),
    ...(view.auto_resume === true ? { autoResume: true } : {}),
    ...(view.last_reply ? { lastReply: view.last_reply } : {}),
    ...(view.last_reply && Number.isFinite(Date.parse(view.last_reply_at ?? "")) ? { lastReplyAt: Date.parse(view.last_reply_at ?? "") } : {}),
    ...(activity ? { activity } : {}),
    ...(quiet === undefined ? {} : { quietSince: quiet }),
    ...(receivedAt === undefined || typeof view.state_seconds !== "number" ? {} : { stateSince: receivedAt - view.state_seconds * 1000 }),
  };
}

function toContext(view: NonNullable<SessionView["context"]>): ContextReading {
  return { tokens: view.tokens, source: view.source, ...(view.window ? { window: view.window } : {}) };
}

export function toMessage(view: MessageView): PeerMessage {
  return {
    id: view.id,
    from: parseFrom(view.from),
    target: view.target,
    session: view.session ?? null,
    state: view.state,
    reason: view.reason ?? null,
    text: view.text ?? null,
    textCut: view.text_cut === true,
  };
}

function encode(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

function encodeBytes(bytes: Uint8Array): string {
  // Chunked, since spreading megabytes into one call overflows the stack.
  let binary = "";
  for (let at = 0; at < bytes.length; at += 0x8000) binary += String.fromCharCode(...bytes.subarray(at, at + 0x8000));
  return btoa(binary);
}

function decode(base64: string): Uint8Array {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index++) bytes[index] = binary.charCodeAt(index);
  return bytes;
}

/** What a person reads when the daemon refuses a launch, keyed by its exit code. */
export function launchRefusal(code: number | undefined, error: string | undefined): string {
  if (code === 2) return `The daemon would not launch that seat: ${error ?? "unknown role or seat"}.`;
  if (code === 5) return `The launch failed on the host: ${error ?? "no reason given"}.`;
  return error ?? "The daemon refused a request.";
}

/** What a person reads when the daemon refuses to open a terminal. */
export function terminalRefusal(reason: unknown, error: string | undefined): string {
  if (reason === "remote_terminal") return "A terminal on the host needs this device's passkey first.";
  return error ?? "The host would not open a terminal.";
}

/** A frame's RFC3339 time under `key`, or nothing where it is absent or unreadable. */
function timeOf<K extends string>(key: K, text: string | undefined): Partial<Record<K, number>> {
  const at = Date.parse(text ?? "");
  return Number.isNaN(at) ? {} : ({ [key]: at } as Record<K, number>);
}

function toDecisions(raw: unknown): PageDecision[] {
  if (!Array.isArray(raw)) return [];
  return (raw as { page_id?: unknown; at?: unknown; dismissed?: unknown }[]).flatMap((each) => {
    const at = Date.parse(String(each?.at ?? ""));
    return typeof each?.page_id === "string" && !Number.isNaN(at) ? [{ pageId: each.page_id, at, dismissed: each.dismissed === true }] : [];
  });
}

export class DaemonHost implements HostConnection {
  readonly canLaunch = true;
  readonly terminals: TerminalChannel = {
    open: (label) =>
      void this.pendingOpens.set(this.request({ type: "spawn", kind: "terminal", ...(this.features.has(TERMINAL_LABEL_FEATURE) ? { label } : {}) }), label),
    close: (id) => void this.request({ type: "close", target: id }),
  };
  // Spawn request ids to the seat they were asked for, until the daemon answers.
  private pendingOpens = new Map<string, string>();
  // Every terminal name seen. Not a seat: never watched for busy, its exit is its own.
  private terminalNames = new Set<string>();
  private launches = new Map<string, string>();
  // Close request ids to the seat they name, until the daemon answers.
  private closes = new Map<string, string>();
  /** Pin writes waiting on the daemon, so a refusal is said rather than dropped. */
  private pinWrites = new Map<string, "pin" | "merge">();
  private widgetWrites = new Set<string>();
  private reopens = new Map<string, string>();
  private dismisses = new Map<string, string>();
  private noticeDismisses = new Map<string, { session: string; notice: string }>();
  private reloads = new Map<string, string>();
  private features = new Set<string>();
  private stopShown: () => void;
  private shownTimer?: ReturnType<typeof setTimeout>;
  private postingConnLog = false;
  private calls = new Map<string, { resolve: (reply: Frame) => void; reject: (error: Error) => void }>();
  private socket?: WebSocket;
  private listeners = new Set<(event: HostEvent) => void>();
  private outbox: string[] = [];
  private open = false;
  // A welcome has come at least once, so a lost socket is a restart to ride out. Before
  // that the host never answered, and the person is told to start it.
  private answered = false;
  // Set by close() and by a refused welcome: no more dials.
  private halted = false;
  // The hour of automatic tries is spent. Only a return to the page or Retry dials again.
  private resting = false;
  // The socket that already ended, so a late close from it is not a second loss.
  private ended?: WebSocket;
  private dialStartedAt = 0;
  // When a frame last arrived, and when the probe still waiting on one went out.
  private lastHeard = 0;
  private probeAt?: number;
  // The ticket request in flight: an answer after a newer dial or a close is dropped.
  private turn = 0;
  // The daemon reads nothing more from this page's earlier dials, by name (COI-3994).
  private readonly linkName = newSendId();
  private dials = 0;
  // What a brokered welcome gave this channel, and how often a token was refused on it.
  private channel?: { daemonId: string; nonce: string; refusals: number };
  private attempt = 0;
  private welcomedAt = 0;
  private redial?: ReturnType<typeof setTimeout>;
  private dialTimer?: ReturnType<typeof setTimeout>;
  // The build that answered first, which is the one that served this page.
  private servedBy?: string;
  // Set on a welcome after a loss, until the sessions list says what to attach.
  private resync = false;
  // Terminal attaches by seat, so a new connection can attach them again with replay.
  private attached = new Map<string, { rows: number; cols: number; count: number }>();
  private watching = new Map<string, { width: number; height: number } | undefined>();
  private nextId = 0;
  // Input has no reply on success, so an error naming one of these is its only failure.
  private inputIds = new Map<string, string>();
  private composeIds = new Map<string, { session: string; sendId: string }>();
  // A daemon without `focus` answers it with an error and is not asked again.
  private focusIds = new Set<string>();
  private focusRefused = false;
  // Input no reply has yet followed, so not known to have arrived (COI-3987).
  private unconfirmed = new Map<number, { session: string; at: number; sendId?: string }>();
  private confirmTimer?: ReturnType<typeof setTimeout>;
  // When the ask that would confirm it left. Timed from there, since a frozen page's
  // clock keeps running while its timers do not.
  private confirmAskedAt?: number;
  private last: { sessions?: Session[]; roles?: HostEvent; typing?: Typing; features?: HostEvent; passkey?: HostEvent; deviceKey?: HostEvent; machineKind?: HostEvent; node?: HostEvent; terminals?: HostEvent; deadSeats?: HostEvent; pins?: HostEvent; dismissals?: HostEvent; notes?: HostEvent; drafts?: HostEvent; widgets?: HostEvent } = {};
  // A write awaiting its answer: the page it decided on, or "" for a merge.
  private dismissWrites = new Map<string, string>();
  private noteWrites = new Set<string>();
  // Secret form answers in flight, by request id, so a refusal finds its card.
  private secretWrites = new Map<string, string>();
  private draftReads = new Set<string>();
  private draftWrites = new Set<string>();
  private sessionViews: SessionView[] = [];
  // The daemon's one-use unlock proof, replaced on every use. An app also rests it in its
  // secure store, so a discarded page still holds it (COI-5411).
  private resumeToken: string | undefined;
  // An unlock the daemon ended (idle, or the Lock button) waits for its person, so
  // neither a proof nor a kept sign-in lifts it behind their back (COI-5407).
  private relocked = false;
  private refs = new Map<string, number>();
  private lastOutput = new Map<string, number>();
  private lastPoke = new Map<string, number>();
  // What arrived since a seat's last attach, so an ask-again can place a lost replay.
  private arrived = new Map<string, { since: number; frames: number; bytes: number }>();
  // What each opened seat's terminal drew, so a reopen asks only for the rest.
  private tails = new ScreenTails();
  private heldDraws = new Map<string, Run[]>();
  private busy = new Set<string>();
  // When each seat's view arrived. Its `quiet_seconds` and `state_seconds` count back
  // from there, so a seat a delta left out keeps its own clock (COI-4030).
  private viewsAt = new Map<string, number>();
  private ticker: ReturnType<typeof setInterval>;
  private refresher: ReturnType<typeof setInterval>;
  private browsers = new Map<string, SharedBrowser>();
  /** Set once the welcome lists `browser`, so an older daemon keeps the empty state. */
  browser?: BrowserChannel;

  // The saved address, which names the device key whatever path is dialed.
  private readonly saved: string;

  constructor(
    private url = DEFAULT_DAEMON_URL,
    private via?: Brokered,
    // Serve, when `url` is the daemon's own listener. Taken after a few lost redials.
    private fallback?: string,
    // A direct connection's secure store, in an app. A brokered one has none.
    private proofs?: ProofStore,
  ) {
    this.saved = fallback ?? url;
    if (proofs && !via) this.restoreProof(proofs);
    this.stopShown = onShown(() => this.postConnLogSoon());
    this.connect();
    this.ticker = setInterval(() => this.settle(), 500);
    // The daemon pushes sessions on change, not on a clock, so quiet times are asked for.
    this.refresher = setInterval(() => this.refreshViews(), REFRESH_MS);
    // A backgrounded tab freezes its timers, so a phone left open redials late or never.
    // Coming back to it is the signal to look at the link at once.
    if (typeof window !== "undefined") {
      window.addEventListener("online", this.wake);
      window.addEventListener("focus", this.wake);
      document.addEventListener("visibilitychange", this.wake);
    }
  }

  /** Where a closed app reads this daemon's widgets. None through the broker. */
  get widgetsUrl(): string {
    return this.via ? "" : widgetsReadUrl(this.url);
  }

  /** True on a connection the broker routes, which the daemon starts locked. */
  get brokered(): boolean {
    return this.via !== undefined;
  }

  linkedSeats(): Promise<LinkedSeat[]> {
    return this.via ? this.via.dial().then(listLinked) : listLinked(this.url);
  }

  // Read beside the first dial, never ahead of it: a cold Keystore or a keychain prompt
  // must not hold the connection. A proof that lands after the welcome is presented then.
  private restoreProof(proofs: ProofStore): void {
    proofs.read(this.saved).then((proof) => {
      if (!proof || this.resumeToken || this.halted) return;
      this.resumeToken = proof;
      if (this.open && this.last.typing) this.resumeUnlock(this.last.typing);
    }, () => undefined);
  }

  // Memory first, then the store. A failed write costs only a later unlock.
  private holdProof(proof: string | undefined): void {
    this.resumeToken = proof;
    if (this.via) return;
    const stored = proof ? this.proofs?.write(this.saved, proof) : this.proofs?.clear(this.saved);
    stored?.catch(() => undefined);
  }

  private connect(): void {
    const via = this.via;
    if (!via) return this.dial(this.url);
    const turn = ++this.turn;
    via.dial().then(
      (url) => {
        if (turn === this.turn && !this.halted) this.dial(url);
      },
      (error: unknown) => {
        if (turn === this.turn && !this.halted) this.dialFailed(error);
      },
    );
  }

  private dialFailed(error: unknown): void {
    const { reason, final } = dialFailure(error, this.answered);
    // No socket ended here, so the guard that drops a second close of one does not apply.
    if (!final) return this.lost(true);
    this.halted = true;
    this.emit({ type: "closed", reason });
  }

  private dial(url: string): void {
    const socket = new WebSocket(url);
    this.socket = socket;
    this.dialStartedAt = Date.now();
    const openedAt = this.dialStartedAt;
    const seq = ++this.dials;
    trackSocket(socket, "main", url, openedAt);
    // A socket this host has moved past must not speak for it.
    socket.addEventListener("open", () => {
      socket.send(JSON.stringify({ type: "hello", format: FORMAT, socket: "main", client: this.linkName, seq }));
      // Sent behind the hello to save a slow link a round trip (COI-4033). Answered
      // after the welcome. A daemon without deltas ignores the field.
      for (const frame of [{ type: "subscribe", channel: "sessions", delta: true }, { type: "roster" }]) socket.send(JSON.stringify({ id: `c${++this.nextId}`, ...frame }));
    });
    socket.addEventListener("message", (event) => {
      if (socket !== this.socket) return;
      this.lastHeard = Date.now();
      this.probeAt = undefined;
      this.receive(JSON.parse(String(event.data)) as Frame);
    });
    socket.addEventListener("close", (event) => {
      recordClose(socket, "main", url, openedAt, event);
      if (socket === this.socket) this.lost();
    });
    this.dialTimer = setTimeout(() => closeAs(socket, `no welcome in ${DIAL_TIMEOUT_MS / 1000}s`), DIAL_TIMEOUT_MS);
  }

  // The socket ended. A host that answered is redialed and the page keeps its state.
  // One that never answered is reported closed.
  private lost(ticketFailed = false): void {
    if (!ticketFailed && this.ended === this.socket) return;
    this.ended = this.socket;
    clearTimeout(this.dialTimer);
    this.open = false;
    this.probeAt = undefined;
    // A new channel has a new nonce, so nothing of this one can unlock it.
    this.channel = undefined;
    for (const call of this.calls.values()) call.reject(new Error("The daemon closed the connection."));
    this.calls.clear();
    this.dropUnconfirmed();
    if (this.halted) return;
    if (!this.answered) {
      this.emit({ type: "closed", reason: "The daemon closed the connection." });
      return;
    }
    // Replies will not come, and keystrokes sent into a dead link must not land later.
    this.pendingOpens.clear();
    this.closes.clear();
    this.secretWrites.clear();
    this.reopens.clear();
    this.dismisses.clear();
    this.noticeDismisses.clear();
    this.reloads.clear();
    this.launches.clear();
    this.outbox = [];
    if (this.welcomedAt && Date.now() - this.welcomedAt >= redialTuning.stableLinkMs) this.attempt = 0;
    this.welcomedAt = 0;
    const delay = backoffDelay(this.attempt);
    if (delay === null) {
      this.resting = true;
      this.emit({ type: "resting" });
      return;
    }
    this.attempt += 1;
    this.emit({ type: "reconnecting", attempt: this.attempt, retryAt: Date.now() + delay });
    this.redial = setTimeout(() => this.dialAgain(), delay);
  }

  private dialAgain(): void {
    this.redial = undefined;
    // The direct listener can stop answering while Serve still does (COI-3437),
    // so a run of lost redials moves this connection to Serve (COI-4031).
    if (this.fallback && this.attempt > DIRECT_REDIALS) {
      this.url = this.fallback;
      this.fallback = undefined;
    }
    this.emit({ type: "reconnecting", attempt: this.attempt, retryAt: null });
    this.connect();
  }

  /** Dials now, from the Retry button. A dial already out is left to finish. A person
   * asking starts the hour of tries over, since the first wait is the short one. */
  retry(): void {
    if (this.redial === undefined && !this.resting) return;
    clearTimeout(this.redial);
    this.resting = false;
    this.attempt = 0;
    this.dialAgain();
  }

  // The person came back, or the network did. Whatever the link claims, look at it now.
  private wake = (): void => {
    if (this.halted || (typeof document !== "undefined" && document.visibilityState !== "visible")) return;
    if (this.redial !== undefined || this.resting) this.retry();
    else if (this.open) this.probe();
    else if (Date.now() - this.dialStartedAt >= WAKE_REDIAL_AFTER_MS) {
      // A dial still out may sit on a path that is gone. Drop it for one on the path now.
      this.ended = this.socket;
      clearTimeout(this.dialTimer);
      closeAs(this.socket, "a wake found the dial still out");
      this.connect();
    }
  };

  // Asks for something small, so a link that carries nothing back shows within seconds.
  // The reply, or any other frame, clears it in the message handler.
  private probe(): void {
    if (!this.open) return;
    this.probeAt ??= Date.now();
    // A `list` reply is the whole roster, 23 KB at 60 seats. A pong is a line (COI-4030).
    this.request(this.features.has(PING_FEATURE) ? { type: "ping" } : { type: "list" });
  }

  private watchLink(now: number): void {
    const unanswered = this.confirmAskedAt !== undefined && now - this.confirmAskedAt >= PROBE_REPLY_MS;
    if (!this.open || (!unanswered && (this.probeAt === undefined || now - this.probeAt < PROBE_REPLY_MS))) return;
    // A half-open socket may never fire close, so the loss is declared here.
    const socket = this.socket;
    this.lost();
    closeAs(socket, `no reply in ${PROBE_REPLY_MS / 1000}s`);
  }

  subscribe(listener: (event: HostEvent) => void): () => void {
    this.listeners.add(listener);
    const tell = (event: HostEvent) => safely("a host listener", () => listener(event));
    if (this.last.roles) tell(this.last.roles);
    if (this.last.sessions) tell({ type: "sessions", sessions: this.last.sessions });
    if (this.last.typing) tell({ type: "typing", typing: this.last.typing });
    if (this.last.passkey) tell(this.last.passkey);
    if (this.last.deviceKey) tell(this.last.deviceKey);
    if (this.last.features) tell(this.last.features);
    if (this.last.machineKind) tell(this.last.machineKind);
    if (this.last.node) tell(this.last.node);
    if (this.last.terminals) tell(this.last.terminals);
    if (this.last.deadSeats) tell(this.last.deadSeats);
    if (this.last.pins) tell(this.last.pins);
    if (this.last.widgets) tell(this.last.widgets);
    if (this.last.dismissals) tell(this.last.dismissals);
    if (this.last.notes) tell(this.last.notes);
    if (this.last.drafts) tell(this.last.drafts);
    return () => this.listeners.delete(listener);
  }

  /** Only a welcome listing `mcp-apps` forwards views. Otherwise the panel says so. */
  get views(): ViewChannel | undefined {
    return this.features.has("mcp-apps") ? this.viewChannel : undefined;
  }

  private viewChannel: ViewChannel = {
    call: async (viewId, method, params) => (await this.exchange({ type: "view_call", view_id: viewId, method, params })).result,
    close: (viewId) => {
      this.request({ type: "view_close", view_id: viewId });
    },
  };

  get ptySize(): boolean {
    return this.features.has(PTY_SIZE_FEATURE);
  }

  /** Only a welcome listing `image-upload` takes an image for a seat. */
  get images(): ImageChannel | undefined {
    if (!this.features.has(IMAGE_UPLOAD_FEATURE)) return undefined;
    return this.features.has(IMAGE_THUMB_FEATURE) ? this.imageReadChannel : this.imageChannel;
  }

  /** Requests for a sent image, whose refusal reasons are this feature's own. */
  private imageReadIds = new Set<string>();

  private imageChannel: ImageChannel = {
    maxBytes: IMAGE_UPLOAD_MAX_BYTES,
    upload: async (sessionId, image) => {
      const data = encodeBytes(new Uint8Array(await image.arrayBuffer()));
      const reply = await this.exchange({ type: "image_upload", session: sessionId, data });
      if (!reply.path) throw new Error("The host took the image but named no file for it.");
      return reply.path;
    },
  };

  private imageReadChannel: ImageChannel = {
    ...this.imageChannel,
    read: async (sessionId, path, full) => {
      const reply = await this.exchange({ type: "image_thumb", session: sessionId, path, ...(full ? { full: true } : {}) }, this.imageReadIds);
      const bytes = reply.data ? decode(reply.data) : new Uint8Array();
      return new Blob([bytes as BlobPart], { type: sniffType(bytes) });
    },
  };

  /** Only a welcome listing `file-upload` and naming its cap takes any file. */
  get files(): FileChannel | undefined {
    const cap = this.fileMaxBytes;
    if (!this.features.has(FILE_UPLOAD_FEATURE) || cap === undefined) return undefined;
    return { maxBytes: cap, budgetBytes: this.fileBudgetBytes, upload: (sessionId, source, progress, signal) => this.uploadFile(sessionId, source, progress, signal) };
  }

  private fileMaxBytes: number | undefined;
  private fileBudgetBytes: number | undefined;
  private fileIds = new Set<string>();

  // One piece out at a time, so typing is never stuck behind more than one.
  private async uploadFile(sessionId: string, source: Source, progress: (sent: number) => void, signal?: AbortSignal): Promise<string> {
    const name = source.name || "file";
    let uploadId: string | undefined;
    let offset = 0;
    // A partial nobody will finish is dropped, whatever stopped it.
    const drop = (): void => void (uploadId && this.open && this.request({ type: "file_upload", upload_id: uploadId, abort: true }));
    const stopped = (words: string): Error => (drop(), new Error(words));
    for (;;) {
      if (signal?.aborted) throw stopped(CANCELLED);
      const want = Math.min(FILE_CHUNK_BYTES, source.size - offset);
      const piece = new Uint8Array(await source.slice(offset, offset + want).arrayBuffer());
      if (piece.length !== want) throw stopped(`${name} changed or could not be read while it uploaded.`);
      const first = uploadId === undefined ? { name, size: source.size } : { upload_id: uploadId };
      const reply = await this.exchange({ type: "file_upload", session: sessionId, ...first, offset, data: encodeBytes(piece) }, this.fileIds).catch((error: unknown) => {
        drop();
        throw error;
      });
      if (reply.offset !== offset + want && !(want === 0 && reply.path)) throw stopped(`The host lost part of ${name}. Send it again.`);
      offset += want;
      uploadId = reply.upload_id;
      progress(offset);
      if (offset >= source.size) {
        if (!reply.path) throw new Error(`The host took ${name} but named no file for it.`);
        return reply.path;
      }
      if (!uploadId) throw new Error(`The host named no upload for ${name}.`);
    }
  }

  /** Only a welcome listing `feedback` keeps a note and screenshots as a record. */
  get feedback(): FeedbackChannel | undefined {
    return this.features.has(FEEDBACK_FEATURE) ? this.feedbackChannel : undefined;
  }

  /** Requests for feedback, whose refusal reasons are this feature's own. */
  private feedbackIds = new Set<string>();
  // A refusal keeps the tokens on the host, so a retry sends only the closing frame.
  private staged = new WeakMap<Blob, { token: string; at: number }>();

  private async stage(image: Blob): Promise<string> {
    const held = this.staged.get(image);
    if (held && Date.now() - held.at < FEEDBACK_TOKEN_MS) return held.token;
    const data = encodeBytes(new Uint8Array(await image.arrayBuffer()));
    const reply = await this.exchange({ type: "feedback_image", data }, this.feedbackIds);
    if (!reply.image) throw new Error("The host took the screenshot but gave no token for it.");
    this.staged.set(image, { token: reply.image, at: Date.now() });
    return reply.image;
  }

  private feedbackChannel: FeedbackChannel = {
    maxBytes: IMAGE_UPLOAD_MAX_BYTES,
    send: async (report, progress) => {
      const total = report.images.length;
      const attempt = async (): Promise<string> => {
        const tokens: string[] = [];
        for (const [done, image] of report.images.entries()) {
          progress?.(done, total);
          tokens.push(await this.stage(image));
        }
        progress?.(total, total);
        const reply = await this.exchange({ type: "feedback", text: report.text, screen: report.context, images: tokens }, this.feedbackIds);
        if (!reply.record) throw new Error("The host took the feedback but named no record for it.");
        return reply.record;
      };
      try {
        return await attempt();
      } catch (error) {
        if (!(error instanceof FeedbackRefused) || error.reason !== "image_expired") throw error;
        // The tokens died, from age or a redial. The pictures go up once more.
        for (const image of report.images) this.staged.delete(image);
        return attempt();
      }
    },
  };

  /** Only a welcome listing `last-reply` answers for a seat's whole last reply. */
  get lastReplies(): LastReplyChannel | undefined {
    return this.features.has("last-reply") ? this.lastReplyChannel : undefined;
  }

  /** Only a welcome listing `link-resolve` with patterns has a connector (COI-4509). */
  get links(): LinkChannel | undefined {
    return this.linkChannel;
  }

  private linkChannel: LinkChannel | undefined;

  async seatHints(session: string): Promise<SeatHints | null> {
    if (!this.features.has("seat-hints")) return null;
    return (await this.exchange({ type: "seat_hints", session })).hints ?? null;
  }

  async discordChannels(): Promise<DiscordChannel[]> {
    if (!this.features.has("discord-channels")) return [];
    return (await this.exchange({ type: "discord_channels" })).channels ?? [];
  }

  private readonly previewChannel: PreviewChannel = { read: async (url) => decodePreview(url, (await this.exchange({ type: "link_preview", url })).preview) };

  get previews(): PreviewChannel | undefined {
    return this.features.has("link-preview") ? this.previewChannel : undefined;
  }

  /** Requests for Linear records, whose refusal reasons are this feature's own. */
  private linearIds = new Set<string>();

  /** Only a welcome listing `linear-records` has one. `linear-write` adds the writes. */
  get linear(): LinearChannel | undefined {
    if (!this.features.has(LINEAR_RECORDS_FEATURE)) return undefined;
    const ask = async (frame: Record<string, unknown>): Promise<unknown> => (await this.exchange(frame, this.linearIds)).linear;
    return {
      write: this.features.has(LINEAR_WRITE_FEATURE),
      list: async () => decodeListing(await ask({ type: "linear_list", list: "waiting" })),
      record: async (key) => decodeRead(await ask({ type: "linear_record", key })),
      comment: async (key, body) => decodePosted(await ask({ type: "linear_comment", key, body })),
      status: async (key, to) => decodeMoved(await ask({ type: "linear_status", key, to })),
    };
  }

  private linksFrom(frame: Frame): LinkChannel | undefined {
    const patterns = decodePatterns(frame.link_patterns);
    if (!this.features.has("link-resolve") || !patterns.length) return undefined;
    return { patterns, resolve: async (refs) => decodeLinks((await this.exchange({ type: "link_resolve", refs })).links) };
  }

  /** Only a welcome listing `transcript` answers for a seat's transcript. */
  get transcripts(): TranscriptChannel | undefined {
    return this.features.has("transcript") ? this.transcriptChannel : undefined;
  }

  private transcriptChannel: TranscriptChannel = {
    read: async (sessionId, options = {}) => {
      const frame = await this.exchange({ type: "transcript", session: sessionId, ...options }, this.transcriptIds);
      return decodeReply(sessionId, frame as unknown as Record<string, unknown>);
    },
    search: async (sessionId, query) => {
      if (!this.features.has("transcript_search")) throw new Error("This host cannot search a transcript yet.");
      const frame = await this.exchange({ type: "transcript_search", session: sessionId, query }, this.transcriptIds);
      return decodeSearch(frame as unknown as Record<string, unknown>);
    },
    searchAll: async (query) => {
      if (!this.features.has("transcript_search_all")) throw new Error("This host cannot search every seat yet.");
      const frame = await this.exchange({ type: "transcript_search", all: true, query }, this.transcriptIds);
      return decodeEverySeat(frame as unknown as Record<string, unknown>);
    },
  };

  /** Only a welcome listing `seat-files` reads them. */
  get seatFiles(): SeatFileChannel | undefined {
    return this.features.has(SEAT_FILES_FEATURE) ? this.seatFileChannel : undefined;
  }

  private seatFileChannel: SeatFileChannel = {
    list: async (sessionId) => {
      const frame = await this.exchange({ type: "seat_files", session: sessionId }, this.seatFileIds);
      return decodeRepos(frame as unknown as Record<string, unknown>);
    },
    read: async (sessionId, repo, path) => {
      const frame = await this.exchange({ type: "seat_file", session: sessionId, repo, path }, this.seatFileIds);
      return decodeFile(frame as unknown as Record<string, unknown>);
    },
  };

  /** Only a welcome listing `media` sends the files a seat shares. */
  get media(): MediaChannel | undefined {
    return this.features.has("media") ? this.mediaChannel : undefined;
  }

  private mediaChannel: MediaChannel = {
    read: async (item, onProgress) => {
      const parts: Uint8Array[] = [];
      let offset = 0;
      for (;;) {
        const frame = await this.exchange({ type: "media_read", media_id: item.id, offset, length: CHUNK_BYTES });
        const bytes = frame.data ? decode(frame.data) : new Uint8Array();
        parts.push(bytes);
        offset += bytes.length;
        onProgress?.(offset);
        if (frame.eof === true || bytes.length === 0) break;
      }
      return new Blob(parts as BlobPart[], { type: item.mime });
    },
  };

  private lastReplyChannel: LastReplyChannel = {
    fetch: async (sessionId) => {
      const frame = await this.exchange({ type: "last_reply", target: sessionId });
      return { text: frame.reply?.text ?? "", truncated: frame.reply?.truncated === true };
    },
  };

  /** Only a welcome listing `passkey` has a ceremony. The page decides if it can run. */
  get passkey(): PasskeyChannel | undefined {
    return this.features.has("passkey") ? this.passkeyChannel : undefined;
  }

  /** Only a welcome listing `host-kind` can set it. */
  get machineKind(): MachineKindChannel | undefined {
    return this.features.has(HOST_KIND_FEATURE) ? this.machineKindChannel : undefined;
  }

  private machineKindChannel: MachineKindChannel = {
    set: async (kind) => {
      const reply = await this.exchange({ type: "host_kind", host_kind: kind });
      const held = parseMachineKind(reply.host_kind);
      if (!held) throw new Error("The daemon named no host kind.");
      return held;
    },
  };

  private setMachineKind(kind: MachineKind | null): void {
    this.last.machineKind = { type: "machine_kind", kind };
    this.emit(this.last.machineKind);
  }

  /** Only a welcome listing `device-key` has one. Without the plugin it says so. */
  get deviceKey(): DeviceKeyChannel | undefined {
    return this.features.has("device-key") ? this.deviceKeyChannel : undefined;
  }

  private deviceKeyDomain?: string;

  // Which of the phone's keys this host takes, one per daemon store (COI-4006).
  // An older daemon names no store, so its address stands in.
  private deviceKeyLabel(): string {
    return this.deviceKeyDomain ? `domain:${this.deviceKeyDomain}` : `address:${this.saved}`;
  }

  // Enrolling does not unlock the connection, so an assertion follows it at once.
  private assertDeviceKey = async (invoke: Invoke): Promise<void> => {
    const label = this.deviceKeyLabel();
    const status = await keyStatus(invoke, label, true);
    if (!status.enrolled || !status.keyId) throw new DeviceKeyError(noKeyYet());
    const notice = biometricNotice(status.biometric);
    if (notice) throw new DeviceKeyError(notice);
    const begun = await this.exchange({ type: "device_assert_begin", key_id: status.keyId });
    const signed = await signChallenge(invoke, String(begun.challenge), UNLOCK_PROMPT, label);
    await this.exchange({ type: "device_assert_finish", key_id: signed.keyId, signature: signed.signature });
  };

  private deviceKeyChannel: DeviceKeyChannel = {
    status: async () => {
      const invoke = bridge();
      if (!invoke) throw new DeviceKeyError(NO_PLUGIN);
      return keyStatus(invoke, this.deviceKeyLabel());
    },
    enroll: async (code) => {
      const invoke = bridge();
      if (!invoke) throw new DeviceKeyError(NO_PLUGIN);
      const label = this.deviceKeyLabel();
      // The code is spent at begin, so a phone that cannot ask is caught first.
      const status = await keyStatus(invoke, label);
      if (!mayEnroll(status)) throw new DeviceKeyError(biometricNotice(status.biometric) ?? NO_PLUGIN);
      const begun = await this.exchange({ type: "device_enroll_begin", enroll_code: code });
      try {
        const key = await enrollKey(invoke, String(begun.challenge), label);
        await this.exchange({ type: "device_enroll_finish", public_key: key.publicKey, attestation: key.attestation, ...(key.attestationKind ? { attestation_kind: key.attestationKind, signature: key.signature } : {}) });
      } catch (error) {
        throw new DeviceKeyError(`${error instanceof Error ? error.message : String(error)} ${KEY_CODE_SPENT}`);
      }
      try {
        await this.assertDeviceKey(invoke);
      } catch (error) {
        const reason = error instanceof DeviceKeyError ? error.reason : undefined;
        throw new DeviceKeyError(`${error instanceof Error ? error.message : String(error)} ${KEY_SET_UP}`, reason);
      }
    },
    assert: async () => {
      const invoke = bridge();
      if (!invoke) throw new DeviceKeyError(NO_PLUGIN);
      await this.assertDeviceKey(invoke);
    },
  };

  get operatorLogins(): OperatorLoginChannel | undefined {
    return this.features.has(OPERATOR_LOGIN_FEATURE) ? this.operatorLoginChannel : undefined;
  }

  private operatorLoginChannel: OperatorLoginChannel = {
    list: async () => parseOperatorLogins((await this.exchange({ type: "logins" })).logins),
    code: async (id, code) => void (await this.exchange({ type: "login_code", login_id: id, login_code: code })),
    cancel: async (id) => void (await this.exchange({ type: "login_cancel", login_id: id })),
  };

  /** Only a welcome listing `approval` holds guarded actions for Kai's key (COI-3960). */
  get approvals(): ApprovalChannel | undefined {
    return this.features.has(APPROVAL_FEATURE) ? this.approvalChannel : undefined;
  }

  // The app signs with its own key, whose plugin adds the approval prefix. Elsewhere a
  // passkey the daemon offered signs. A deny needs the same proof as an approve.
  private approvalChannel: ApprovalChannel = {
    list: async () => parseApprovals((await this.exchange({ type: "approvals" })).approvals),
    answer: async (id, approve) => {
      const begun = await this.exchange({ type: "approval_begin", approval_id: id });
      const invoke = this.features.has("device-key") ? bridge() : null;
      const label = this.deviceKeyLabel();
      const status = invoke ? await keyStatus(invoke, label).catch(() => null) : null;
      const signer = pickSigner({ deviceKey: !!status?.enrolled, passkeyOffered: begun.options !== undefined, passkeyUsable: passkeySupport() === null });
      if (signer === "device-key" && invoke) {
        // Sudo has a challenge per verdict, so an answer is signed and never claimed.
        const challenge = approve && begun.approve_challenge ? begun.approve_challenge : begun.challenge;
        const signed = await signApproval(invoke, String(challenge), approvePrompt(approve), label);
        await this.exchange({ type: "approval_answer", approval_id: id, approve, key_id: signed.keyId, signature: signed.signature });
        return;
      }
      if (signer === "passkey") {
        const credential = await getCredential(begun.options);
        await this.exchange({ type: "approval_answer", approval_id: id, approve, credential });
        return;
      }
      throw new Error(NO_SIGNER);
    },
  };

  private passkeyChannel: PasskeyChannel = {
    enroll: async (code) => {
      const unsupported = passkeySupport();
      if (unsupported) throw new PasskeyError(unsupported);
      const begun = await this.exchange({ type: "passkey_enroll_begin", enroll_code: code });
      try {
        const credential = await createCredential(begun.options);
        await this.exchange({ type: "passkey_enroll_finish", credential });
      } catch (error) {
        throw new PasskeyError(`${error instanceof Error ? error.message : String(error)} ${CODE_SPENT}`);
      }
    },
    assert: async () => {
      const unsupported = passkeySupport();
      if (unsupported) throw new PasskeyError(unsupported);
      const begun = await this.exchange({ type: "passkey_assert_begin" });
      const credential = await getCredential(begun.options);
      await this.exchange({ type: "passkey_assert_finish", credential });
    },
  };

  /** Only a welcome listing `web-push` answers `push_*`. */
  get push(): PushChannel | undefined {
    return this.features.has(PUSH_FEATURE) ? this.pushChannel : undefined;
  }

  private pushChannel: PushChannel = {
    key: async () => {
      const { key } = await this.exchange({ type: "push_key" });
      if (!key) throw new Error("The daemon sent no push key.");
      return key;
    },
    subscribe: async (push) => void (await this.exchange({ type: "push_subscribe", push })),
    unsubscribe: async (endpoint) => void (await this.exchange({ type: "push_unsubscribe", push: { endpoint } })),
  };

  /** One request, settled by the reply or the `error` that echoes its id. */
  private exchange(frame: Record<string, unknown>, track?: Set<string>): Promise<Frame> {
    // Between a loss and the next welcome nothing is sent or queued, so nothing
    // would settle the call (COI-3988).
    if (this.answered && !this.open) return Promise.reject(new Error("The host is reconnecting."));
    return new Promise((resolve, reject) => {
      const id = this.request(frame);
      track?.add(id);
      this.calls.set(id, { resolve, reject });
    });
  }

  /** Only a daemon whose welcome lists `page-views` counts a page opened (COI-5679). */
  get pageViews(): PageViewChannel | undefined {
    if (!this.features.has(PAGE_VIEWS_FEATURE)) return undefined;
    return {
      opened: async (page) => {
        const frame = await this.exchange({ type: "page_view", page_id: page });
        return { views: frame.views ?? 0, lastViewed: frame.last_viewed || undefined };
      },
      counts: async () => {
        const frame = await this.exchange({ type: "page_views_get" });
        return Object.fromEntries(Object.entries(frame.page_views ?? {}).map(([page, count]) => [page, { views: count.views, lastViewed: count.last_viewed || undefined }]));
      },
    };
  }

  /** Only a durable host's welcome lists `page-store`. */
  get pageStore(): PageStoreChannel | undefined {
    return this.features.has(PAGE_STORE_FEATURE) ? this.pageStoreChannel : undefined;
  }

  get readsHarness(): boolean {
    return this.features.has("harness");
  }

  get cancelTimer(): ((timerId: string) => Promise<void>) | undefined {
    if (!this.features.has("seat-timers")) return undefined;
    return async (timerId) => {
      await this.exchange({ type: "timer_cancel", target: timerId });
    };
  }

  get pageReply(): ((artifactId: string, text: string) => Promise<ReplyReceipt>) | undefined {
    if (!this.features.has(PAGE_REPLY_FEATURE)) return undefined;
    return async (artifactId, text) => {
      const frame = await this.storeExchange({ type: "page_reply", artifact_id: artifactId, body: text });
      return { delivered: (frame.delivered ?? 0) > 0, seat: frame.session, queued: frame.state === "queued" };
    };
  }

  get publishedReply(): ((page: string, text: string) => Promise<ReplyReceipt>) | undefined {
    if (!this.features.has(PUBLISHED_REPLY_FEATURE)) return undefined;
    return async (page, text) => {
      try {
        const frame = await this.storeExchange({ type: "page_reply", artifact_id: page, body: text });
        return { delivered: (frame.delivered ?? 0) > 0, seat: frame.session, queued: frame.state === "queued" };
      } catch (error) {
        // A page this daemon did not publish reads as a hosted one that is not here.
        if (error instanceof PageStoreRefused && (error.reason === "no_artifact" || error.reason === "not_durable")) throw new PageStoreRefused("not_published_here", STORE_WORDS.not_published_here!);
        throw error;
      }
    };
  }

  // A request sent with the socket down would never be answered, so it is refused here.
  private pageStoreChannel: PageStoreChannel = {
    read: async (artifactId, sinceRev) => {
      const frame = await this.storeExchange({ type: "page_store_get", artifact_id: artifactId, ...(sinceRev === undefined ? {} : { since_rev: sinceRev }) });
      return { rev: frame.rev ?? 0, entries: storeEntries(frame.entries), full: frame.full === true };
    },
    write: async (artifactId, key, value) => {
      const frame = await this.storeExchange({ type: "page_store_put", artifact_id: artifactId, key, value: value === undefined ? null : value });
      return { rev: frame.rev ?? 0 };
    },
  };

  private storeExchange(frame: Record<string, unknown>): Promise<Frame> {
    if (!this.open) return Promise.reject(new PageStoreRefused("offline", "The machine is not connected, so the page cannot reach its answers."));
    return this.exchange(frame, this.pageStoreIds);
  }

  private pageStoreIds = new Set<string>();

  /** Requests for a transcript, whose refusal reasons are this feature's own. */
  private transcriptIds = new Set<string>();
  private seatFileIds = new Set<string>();

  attach(sessionId: string, rows: number, cols: number): void {
    this.refs.set(sessionId, (this.refs.get(sessionId) ?? 0) + 1);
    this.attached.set(sessionId, { rows, cols, count: (this.attached.get(sessionId)?.count ?? 0) + 1 });
    this.lastPoke.set(sessionId, Date.now());
    this.arrived.set(sessionId, { since: Date.now(), frames: 0, bytes: 0 });
    this.request({ type: "attach", session: sessionId, replay: true, rows, cols, ...this.resumeFrom(sessionId), ...(this.ptySize ? { scales: true } : {}) });
  }

  // Keeps what the terminal held for the host's answer and names where the host goes on.
  private resumeFrom(sessionId: string): { offset?: number } {
    this.tails.keep(sessionId, this.runOf(sessionId));
    const held = this.tails.resume(sessionId);
    if (!held) return {};
    this.heldDraws.set(sessionId, held.runs);
    return { offset: held.end };
  }

  // Drawn at once, a new xterm parsed them at 80x24, before the host's `size` (COI-3839).
  private drawHeld(sessionId: string): void {
    const runs = this.heldDraws.get(sessionId);
    if (!runs) return;
    this.heldDraws.delete(sessionId);
    // Each run at its own size, then the host's, unless it was all at the host's.
    const now = this.tails.sizeOf(sessionId);
    const resized = now !== undefined && runs.some((run) => run.size && !sameSize(run.size, now));
    for (const run of runs) {
      if (resized && run.size) this.emit({ type: "size", sessionId, ...run.size });
      this.emit({ type: "output", sessionId, data: run.data });
    }
    if (resized) this.emit({ type: "size", sessionId, ...now });
  }

  private runOf = (name: string): string => {
    const view = this.sessionViews.find((each) => each.name === name);
    return `${view?.started ?? ""}/${view?.pid ?? ""}`;
  };

  replay(sessionId: string): void {
    const shown = this.attached.get(sessionId);
    const got = this.arrived.get(sessionId);
    // Zero frames, socket open: lost before here. Frames that never drew: in the pane.
    console.warn(`aterm: asking ${sessionId} for its screen again, ${got ? `${got.frames} frame(s), ${got.bytes} byte(s) in ${Date.now() - got.since} ms since the last attach` : "no attach on record"}, socket ${this.open ? "open" : "closed"}, ${this.outbox.length} queued`);
    this.lastPoke.set(sessionId, Date.now());
    // The screen is asked for whole, since the one drawn never showed.
    this.tails.clear(sessionId);
    const box = shown ? { rows: shown.rows, cols: shown.cols, ...(this.ptySize ? { scales: true } : {}) } : {};
    this.request({ type: "attach", session: sessionId, replay: true, ...box });
  }

  // The activity monitor holds its own reference, so closing a terminal tab
  // leaves the seat watched and the daemon never sees a detach for it.
  detach(sessionId: string): void {
    const shown = this.attached.get(sessionId);
    if (shown && shown.count > 1) shown.count -= 1;
    else this.attached.delete(sessionId);
    const left = (this.refs.get(sessionId) ?? 1) - 1;
    if (left > 0) {
      this.refs.set(sessionId, left);
      return;
    }
    this.refs.delete(sessionId);
    this.arrived.delete(sessionId);
    this.heldDraws.delete(sessionId);
    this.request({ type: "detach", session: sessionId });
  }

  input(sessionId: string, data: string, inputId?: string): void {
    this.lastPoke.set(sessionId, Date.now());
    // A closed socket drops what is sent. Say so rather than lose it unseen.
    if (!this.open && this.answered) {
      this.emit({ type: "input_refused", text: NOT_SENT_CLOSED });
      return;
    }
    this.inputIds.set(this.request({ type: "input", session: sessionId, data: encode(data), ...(inputId && this.canInputId ? { input_id: inputId } : {}) }), sessionId);
    if (this.inputIds.size > INPUT_IDS_KEPT) this.inputIds.delete(this.inputIds.keys().next().value as string);
    this.unconfirmed.set(this.nextId, { session: sessionId, at: Date.now() });
    clearTimeout(this.confirmTimer);
    this.confirmTimer = setTimeout(() => {
      if (this.open) this.confirmAskedAt ??= Date.now();
      this.probe();
    }, CONFIRM_AFTER_MS);
  }

  get canInputId(): boolean {
    return this.features.has(INPUT_ID_FEATURE);
  }

  get canCompose(): boolean {
    return this.features.has(COMPOSE_FEATURE);
  }

  /** One composer send. The host holds it once its `composed` receipt says so. */
  compose(sessionId: string, body: string, paths: readonly string[], sendId: string): void {
    this.lastPoke.set(sessionId, Date.now());
    if (!this.open && this.answered) {
      this.emit({ type: "input_refused", text: NOT_SENT_CLOSED });
      this.emit({ type: "compose_lost", session: sessionId, sendId });
      return;
    }
    const id = this.request({ type: "compose", session: sessionId, body, send_id: sendId, ...(paths.length ? { paths } : {}) });
    this.composeIds.set(id, { session: sessionId, sendId });
    if (this.composeIds.size > COMPOSE_IDS_KEPT) this.composeIds.delete(this.composeIds.keys().next().value as string);
    // The receipt is the reply, so a send the link swallows shows in seconds like input.
    this.unconfirmed.set(this.nextId, { session: sessionId, at: Date.now(), sendId });
    clearTimeout(this.confirmTimer);
    this.confirmTimer = setTimeout(() => {
      if (this.open) this.confirmAskedAt ??= Date.now();
      this.probe();
    }, CONFIRM_AFTER_MS);
  }

  // The daemon reads a connection's frames in order, so a reply proves earlier input.
  private confirm(id: string): void {
    const upTo = Number(id.slice(1));
    for (const sent of this.unconfirmed.keys()) if (sent <= upTo) this.unconfirmed.delete(sent);
    if (!this.unconfirmed.size) this.confirmAskedAt = undefined;
  }

  // The link died with input that may never have arrived. Each seat's sends say so.
  private dropUnconfirmed(): void {
    clearTimeout(this.confirmTimer);
    this.confirmAskedAt = undefined;
    const since = new Map<string, number>();
    for (const { session, at, sendId } of this.unconfirmed.values()) {
      // A compose is named by its id, so only that send is unconfirmed.
      if (sendId) this.emit({ type: "compose_lost", session, sendId });
      else since.set(session, Math.min(at, since.get(session) ?? at));
    }
    this.unconfirmed.clear();
    for (const [session, at] of since) this.emit({ type: "input_unconfirmed", session, since: at });
  }

  resize(sessionId: string, rows: number, cols: number): void {
    const shown = this.attached.get(sessionId);
    if (shown) Object.assign(shown, { rows, cols });
    this.lastPoke.set(sessionId, Date.now());
    this.request({ type: "resize", session: sessionId, rows, cols });
  }

  /** A person is looking at this seat. A `latest` daemon sizes the PTY to this box. */
  focus(sessionId: string): void {
    if (!this.open || !this.ptySize || this.focusRefused) return;
    this.focusIds.add(this.request({ type: "focus", session: sessionId }));
  }

  answer(askId: string, picks: number[], text?: string): void {
    this.request({ type: "answer", ask_id: askId, picks, ...(text ? { text } : {}) });
  }

  cancelAsk(askId: string): void {
    this.request({ type: "cancel_ask", ask_id: askId });
  }

  closeSeat(session: string, ref: string, force = false): void {
    this.closes.set(this.request({ type: "close", target: `${session}@${ref}`, ...(force ? { force: true } : {}) }), session);
  }

  reopenSeat(session: string, ref: string): void {
    this.reopens.set(this.request({ type: "reopen", target: `${session}@${ref}` }), session);
  }

  get canType(): boolean {
    return this.open && this.last.typing?.allowed === true;
  }

  get canReopen(): boolean {
    return this.features.has("reopen");
  }

  dismissNotice(session: string, notice: string): void {
    this.noticeDismisses.set(this.request({ type: "dismiss_notice", session, text: notice }), { session, notice });
  }

  get canDismissNotice(): boolean {
    return this.features.has("notices");
  }

  dismissSeat(session: string, ref: string): void {
    this.dismisses.set(this.request({ type: "dismiss", target: `${session}@${ref}` }), session);
  }

  get canDismiss(): boolean {
    return this.features.has("dismiss");
  }

  get sharedPins(): boolean {
    return this.features.has("pins");
  }

  setPin(session: string, pinned: boolean): void {
    this.pinWrites.set(this.request({ type: "pin", session, pinned }), "pin");
  }

  mergePins(pins: Pins): void {
    this.pinWrites.set(this.request({ type: "pins_merge", pins: { pinned: pins.pinned, unpinned: pins.unpinned } }), "merge");
  }

  get hasWidgets(): boolean {
    return this.features.has("widgets");
  }

  removeWidget(widgetId: string): void {
    this.widgetWrites.add(this.request({ type: "widget_remove", widget_id: widgetId }));
  }

  dismissPage(pageId: string, dismissed: boolean): void {
    this.dismissWrites.set(this.request({ type: "page_dismiss", page_id: pageId, dismissed }), pageId);
  }

  answerSecret(askId: string, value: string): void {
    this.secretWrites.set(this.request({ type: "secret_answer", ask_id: askId, secret: value }), askId);
  }

  cancelSecret(askId: string): void {
    this.secretWrites.set(this.request({ type: "secret_cancel", ask_id: askId }), askId);
  }

  markNoticeSeen(notifyId: string): void {
    if (this.features.has(NOTICE_LOG_FEATURE)) this.request({ type: "notice_seen", notify_id: notifyId });
  }

  dismissNote(noteId: string): void {
    this.noteWrites.add(this.request({ type: "note_dismiss", note_id: noteId }));
  }

  restoreDraft(draftId: string): void {
    this.draftWrites.add(this.request({ type: "draft_restore", draft_id: draftId }));
  }

  discardDraft(draftId: string): void {
    this.draftWrites.add(this.request({ type: "draft_discard", draft_id: draftId }));
  }

  seeDraft(draftId: string): void {
    this.draftWrites.add(this.request({ type: "draft_seen", draft_id: draftId }));
  }

  /** A locked device is refused this, and asks again once it may type. */
  private readDrafts(): void {
    if (this.features.has(DRAFT_STASH_FEATURE)) this.draftReads.add(this.request({ type: "drafts" }));
  }

  mergeDismissals(decisions: PageDecision[]): void {
    const dismissals = decisions.map((each) => ({ page_id: each.pageId, at: new Date(each.at).toISOString(), dismissed: each.dismissed }));
    this.dismissWrites.set(this.request({ type: "page_dismissals_merge", dismissals }), "");
  }

  reloadSeat(session: string, ref: string): void {
    this.reloads.set(this.request({ type: "reload", target: `${session}@${ref}` }), session);
  }

  get canReload(): boolean {
    return this.features.has("reload");
  }

  get canAutoResume(): boolean {
    return this.features.has(AUTO_RESUME_FEATURE);
  }

  setAutoResume(session: string, on: boolean): void {
    this.request({ type: "auto_resume", session, auto_resume: on });
  }

  launch(role: string, seat: string): void {
    const id = this.request({ type: "launch", role, seat });
    this.launches.set(id, role);
    this.emit({ type: "launch", role, state: "starting", text: `Opening ${role} on ${seat}. Its window opens on the host.` });
  }

  close(): void {
    this.halted = true;
    clearInterval(this.ticker);
    clearInterval(this.refresher);
    clearTimeout(this.redial);
    clearTimeout(this.dialTimer);
    clearTimeout(this.confirmTimer);
    clearTimeout(this.shownTimer);
    this.stopShown();
    if (typeof window !== "undefined") {
      window.removeEventListener("online", this.wake);
      window.removeEventListener("focus", this.wake);
      document.removeEventListener("visibilitychange", this.wake);
    }
    this.listeners.clear();
    closeAs(this.socket, "the page let the host go");
  }

  private browserChannel(features: readonly string[]): BrowserChannel {
    return {
      watch: (session, size) => {
        this.watching.set(session, size);
        this.request({ type: "browser_watch", session, ...(size ?? {}) });
      },
      unwatch: (session) => {
        this.browsers.delete(session);
        this.watching.delete(session);
        this.request({ type: "browser_unwatch", session });
      },
      control: (session, take, force) => void this.request({ type: "browser_control", session, take, ...(force ? { force } : {}) }),
      input: (session: string, kind: InputKind, params: Record<string, unknown>) => void this.request({ type: "browser_input", session, kind, params }),
      navigate: (session, url) => void this.request({ type: "browser_navigate", session, url }),
      ...(features.includes(BROWSER_CLOSE_FEATURE) ? { close: (session: string) => void this.request({ type: "browser_close", session }) } : {}),
    };
  }

  /** Watch every live seat without replay or resize, to see when it is busy. */
  private monitor(): void {
    const live = new Set(this.sessionViews.map((view) => view.name));
    for (const name of live) {
      if (this.refs.has(name)) continue;
      this.refs.set(name, 1);
      this.request({ type: "attach", session: name, replay: false });
    }
    for (const name of [...this.refs.keys()]) {
      if (!live.has(name) && !this.terminalNames.has(name)) {
        this.refs.delete(name);
        this.busy.delete(name);
      }
    }
  }

  private refreshViews(): void {
    if (!this.open || (typeof document !== "undefined" && document.visibilityState !== "visible")) return;
    this.probe();
  }

  private settle(): void {
    const now = Date.now();
    this.watchLink(now);
    let changed = false;
    for (const name of [...this.busy]) {
      if (now - (this.lastOutput.get(name) ?? 0) > BUSY_WINDOW_MS) {
        this.busy.delete(name);
        changed = true;
      }
    }
    if (changed) this.publishSessions();
  }

  private counted(name: string, data: Uint8Array): Uint8Array {
    const got = this.arrived.get(name);
    if (got) {
      got.frames += 1;
      got.bytes += data.length;
    }
    return data;
  }

  private noteOutput(name: string): void {
    const now = Date.now();
    if (this.terminalNames.has(name) || now - (this.lastPoke.get(name) ?? 0) < SELF_WINDOW_MS) return;
    this.lastOutput.set(name, now);
    if (!this.busy.has(name)) {
      this.busy.add(name);
      this.publishSessions();
    }
  }

  private publishSessions(): void {
    this.last.sessions = this.sessionViews.map((view) => {
      const at = this.viewsAt.get(view.name) ?? Date.now();
      return toSession(view, this.busy.has(view.name), quietSince(view.quiet_seconds, at, this.lastOutput.get(view.name)), at);
    });
    this.emit({ type: "sessions", sessions: this.last.sessions });
  }

  private request(frame: Record<string, unknown>): string {
    const id = `c${++this.nextId}`;
    const line = JSON.stringify({ id, ...frame });
    if (this.open) this.socket?.send(line);
    // After a loss the screen is locked and state is re-attached from what is held.
    else if (!this.answered) this.outbox.push(line);
    return id;
  }

  // Seats and browsers come back on the new connection. A seat with a terminal replays
  // into a cleared screen, and one only watched for activity does not.
  private reattach(): void {
    this.resync = false;
    const live = new Set([...this.sessionViews.map((view) => view.name), ...this.terminalNames]);
    for (const name of this.refs.keys()) {
      if (!live.has(name)) continue;
      const shown = this.attached.get(name);
      if (shown) {
        this.lastPoke.set(name, Date.now());
        this.arrived.set(name, { since: Date.now(), frames: 0, bytes: 0 });
      }
      const box = shown ? { rows: shown.rows, cols: shown.cols, ...(this.ptySize ? { scales: true } : {}) } : {};
      this.request({ type: "attach", session: name, replay: shown !== undefined, ...(shown ? this.resumeFrom(name) : {}), ...box });
    }
    for (const [session, size] of this.watching) this.request({ type: "browser_watch", session, ...(size ?? {}) });
  }

  private receive(frame: Frame): void {
    if (frame.id?.startsWith("c")) this.confirm(frame.id);
    switch (frame.type) {
      case "welcome": {
        clearTimeout(this.dialTimer);
        if (frame.error || frame.format !== FORMAT) {
          // A daemon that refuses or speaks another format will not change by waiting.
          this.halted = true;
          this.emit({ type: "closed", reason: frame.error ?? `The daemon speaks ${frame.format}.` });
          closeAs(this.socket, "the welcome refused this client");
          return;
        }
        this.open = true;
        this.welcomedAt = Date.now();
        const redialed = this.answered;
        this.answered = true;
        this.servedBy ??= frame.version;
        this.resync = redialed;
        if (redialed) this.emit({ type: "reconnected", newerBuild: differentBuild(this.servedBy, frame.version) });
        this.browser = frame.features?.includes(BROWSER_FEATURE) ? this.browserChannel(frame.features) : undefined;
        this.setTyping(parseTyping(frame.typing));
        this.features = new Set(frame.features ?? []);
        this.fileMaxBytes = typeof frame.file_max_bytes === "number" && frame.file_max_bytes > 0 ? frame.file_max_bytes : undefined;
        this.fileBudgetBytes = typeof frame.file_budget_bytes === "number" && frame.file_budget_bytes > 0 ? frame.file_budget_bytes : undefined;
        this.linkChannel = this.linksFrom(frame);
        this.focusRefused = false;
        if (this.features.has(CONN_LOG_FEATURE)) this.postConnLog();
        this.resumeUnlock(parseTyping(frame.typing));
        this.last.passkey = { type: "passkey", available: this.features.has("passkey") };
        this.emit(this.last.passkey);
        this.last.deviceKey = { type: "device_key", available: this.features.has("device-key") };
        this.emit(this.last.deviceKey);
        this.setMachineKind(this.features.has(HOST_KIND_FEATURE) ? (parseMachineKind(frame.host_kind) ?? null) : null);
        this.last.node = { type: "node", node: nodeOf(frame) };
        this.emit(this.last.node);
        // A daemon rolled back below `widgets` sends no set to replace the last one.
        if (!this.features.has("widgets") && this.last.widgets) {
          this.last.widgets = undefined;
          this.emit({ type: "widgets", widgets: [] });
        }
        this.deviceKeyDomain = typeof frame.device_key_domain === "string" && frame.device_key_domain !== "" ? frame.device_key_domain : undefined;
        const feedback = this.features.has(FEEDBACK_FEATURE);
        this.last.features = { type: "features", terminals: this.features.has("terminals"), ...(this.features.has("page-dismissals") ? { pageDismissals: true as const } : {}), ...(this.features.has(NOTES_FEATURE) ? { notes: true as const } : {}), ...(this.features.has(PUSH_FEATURE) ? { webPush: true as const } : {}), ...(feedback ? { feedback: true as const } : {}), ...(frame.version ? { daemonVersion: frame.version } : {}) };
        this.emit(this.last.features);
        if (this.features.has(NOTICE_LOG_FEATURE)) this.emit({ type: "notice_log" });
        if (this.features.has(NOTIFY_LOG_FEATURE) && this.features.has("notify")) this.request({ type: "notify_log" });
        if (this.features.has("mcp-apps") || this.features.has("artifacts")) this.request({ type: "subscribe", channel: "views" });
        // A client that can show a page subscribes. Without a host browser it stays out,
        // but the Android app takes it: no host's browser opens on a phone (COI-3559).
        if (this.features.has(OPEN_URL_FEATURE) && (this.features.has(BROWSER_FEATURE) || inAndroidApp())) this.request({ type: "subscribe", channel: "open_url" });
        // The daemon replays each seat's shelf on subscribe, so a reconnect restores it.
        if (this.features.has("media")) this.request({ type: "subscribe", channel: "media" });
        this.readDrafts();
        for (const line of this.outbox.splice(0)) this.socket?.send(this.ptySize ? withScales(line) : line);
        if (this.via && frame.unlock?.daemon_id && frame.unlock.nonce && this.features.has(UNLOCK_FEATURE)) {
          this.channel = { daemonId: frame.unlock.daemon_id, nonce: frame.unlock.nonce, refusals: 0 };
          if (!this.relocked) void this.unlockChannel();
        }
        return;
      }
      case "ask":
        if (frame.ask) this.emit({ type: "ask", ask: toAsk(frame.ask) });
        return;
      case "secret_ask":
        if (frame.secret_ask) {
          const { id, session, from = "", path, note = "", asked } = frame.secret_ask;
          this.emit({ type: "secret_ask", ask: { id, session, from, path, note, at: Date.parse(asked ?? "") || Date.now() } });
        }
        return;
      case "secret_settled":
        if (frame.ask_id) this.emit({ type: "secret_settled", id: frame.ask_id });
        return;
      case "secret_stored":
      case "secret_cancelled":
        if (frame.id) this.secretWrites.delete(frame.id);
        return;
      case "asked":
        if (frame.ask_id) this.emit({ type: "asked", id: frame.ask_id, outcome: (frame.state ?? "answered") as AskOutcome, ...(frame.picks ? { picks: frame.picks } : {}), ...(frame.text ? { text: frame.text } : {}) });
        return;
      case "sessions_delta": {
        const at = Date.now();
        const gone = new Set(frame.removed ?? []);
        const changed = new Map((frame.sessions ?? []).map((view) => [view.name, view]));
        for (const name of gone) this.viewsAt.delete(name);
        for (const name of changed.keys()) this.viewsAt.set(name, at);
        const kept = this.sessionViews.filter((view) => !gone.has(view.name)).map((view) => changed.get(view.name) ?? view);
        const known = new Set(kept.map((view) => view.name));
        this.sessionViews = [...kept, ...[...changed.values()].filter((view) => !known.has(view.name))];
        this.monitor();
        this.publishSessions();
        return;
      }
      case "sessions": {
        this.sessionViews = frame.sessions ?? [];
        const at = Date.now();
        this.viewsAt = new Map(this.sessionViews.map((view) => [view.name, at]));
        for (const { name } of frame.terminals ?? []) this.terminalNames.add(name);
        if (this.resync) this.reattach();
        this.monitor();
        this.publishSessions();
        // Absent means none, so a daemon with no shells still reports a list.
        this.last.terminals = { type: "terminals", terminals: (frame.terminals ?? []).map(({ name, label }) => (label ? { id: name, label } : { id: name })) };
        this.emit(this.last.terminals);
        this.last.deadSeats = { type: "dead_seats", seats: toDeadSeats(frame.dead) };
        this.emit(this.last.deadSeats);
        return;
      }
      case "pins":
        if (frame.id) this.pinWrites.delete(frame.id);
        this.last.pins = { type: "pins", pins: pinsFrom(frame.pins) };
        this.emit(this.last.pins);
        return;
      case "widgets":
        // A set answers every removal in flight: the daemon sends no id with it.
        this.widgetWrites.clear();
        this.last.widgets = { type: "widgets", widgets: decodeWidgets(frame.widgets) };
        this.emit(this.last.widgets);
        return;
      case "page_dismissals": {
        const own = frame.id ? this.dismissWrites.get(frame.id) : undefined;
        if (frame.id) this.dismissWrites.delete(frame.id);
        const dismissals = toDecisions(frame.dismissals);
        this.last.dismissals = { type: "page_dismissals", dismissals };
        this.emit({ type: "page_dismissals", dismissals, ...(own ? { own } : {}) });
        return;
      }
      case "notes": {
        // A set answers the dismissal that asked for it.
        if (frame.id) this.noteWrites.delete(frame.id);
        this.last.notes = { type: "notes", notes: decodeNotes(frame.notes) };
        this.emit(this.last.notes);
        return;
      }
      case "drafts": {
        if (frame.id) {
          this.draftReads.delete(frame.id);
          this.draftWrites.delete(frame.id);
        }
        this.last.drafts = { type: "drafts", drafts: decodeDrafts(frame.drafts) };
        this.emit(this.last.drafts);
        return;
      }
      case "drafts_changed":
        return this.readDrafts();
      case "spawned": {
        const label = frame.id ? this.pendingOpens.get(frame.id) : undefined;
        if (label === undefined || !frame.session) return;
        this.pendingOpens.delete(frame.id!);
        this.terminalNames.add(frame.session);
        this.emit({ type: "terminal_opened", label, id: frame.session });
        return;
      }
      case "exit":
      case "exited":
        if (frame.session && this.terminalNames.has(frame.session)) this.emit({ type: "terminal_exit", id: frame.session, code: frame.code ?? 0 });
        return;
      case "view":
        if (frame.view && frame.session) this.emit({ type: "view", view: toView(frame.session, frame.view) });
        return;
      case "view_update":
        if (frame.view_id) this.emit({ type: "view_update", id: frame.view_id, ...(frame.tool_result ? { toolResult: frame.tool_result } : {}), ...(frame.cancelled ? { cancelled: frame.cancelled } : {}) });
        return;
      case "view_closed":
        if (frame.view_id) this.emit({ type: "view_closed", id: frame.view_id });
        return;
      case "artifact":
        if (frame.artifact && frame.session) {
          const page = frame.artifact;
          this.emit({
            type: "artifact",
            artifact: { id: page.id, session: frame.session, title: page.title ?? "", origin: page.origin === "treehouse" ? "treehouse" : "claude.ai", url: page.url ?? "", html: page.html ?? "", standing: page.standing === true, waiting: page.waiting === true, seatEnded: page.seat_ended === true, ...(typeof page.store_rev === "number" ? { storeRev: page.store_rev } : {}), ...timeOf("updatedAt", page.updated_at), ...timeOf("endedAt", page.ended_at) },
          });
        }
        return;
      case "artifact_update":
        if (frame.artifact_id) this.emit({ type: "artifact_update", id: frame.artifact_id, ...(frame.waiting === undefined ? {} : { waiting: frame.waiting }), ...(frame.seat_ended === undefined ? {} : { seatEnded: frame.seat_ended }), ...timeOf("endedAt", frame.ended_at) });
        return;
      case "page_store_changed":
        if (frame.artifact_id && typeof frame.rev === "number") this.emit({ type: "page_store_changed", id: frame.artifact_id, rev: frame.rev, entries: storeEntries(frame.entries) });
        return;
      case "artifact_closed":
        if (frame.artifact_id) this.emit({ type: "artifact_closed", id: frame.artifact_id });
        return;
      case "artifact_focus":
        if (frame.artifact_id) this.emit({ type: "artifact_focus", session: frame.session ?? "", id: frame.artifact_id });
        return;
      case "view_result":
      case "last_reply":
      case "transcript":
      case "transcript_search":
      case "seat_files":
      case "seat_file":
      case "media_data":
      case "image_uploaded":
      case "file_uploaded":
      case "image_thumb":
      case "feedback_image_saved":
      case "feedback_saved":
      case "passkey_enroll_options":
      case "passkey_enrolled":
      case "passkey_assert_options":
      case "logins":
      case "approvals":
      case "link_resolve":
      case "linear_list":
      case "linear_record":
      case "linear_comment":
      case "linear_status":
      case "discord_channels":
      case "seat_hints":
      case "link_preview":
      case "approval_options":
      case "approval_settled":
      case "passkey_asserted":
      case "push_key":
      case "push_subscribed":
      case "push_unsubscribed":
      case "device_enroll_challenge":
      case "page_store":
      case "page_stored":
      case "page_replied":
      case "timer_cancelled":
      case "device_enrolled":
      case "device_assert_challenge":
      case "device_asserted":
      case "resumed":
      case "conn_logged":
      case "host_kind": {
        // Only unlock replies carry a proof. Absent means no resume window.
        if (UNLOCKED_REPLIES.has(frame.type)) this.holdProof(resumeProof(frame));
        // A push has no id, and a reply to a set names the kind held, so either redraws.
        if (frame.type === "host_kind" && this.features.has(HOST_KIND_FEATURE)) {
          const kind = parseMachineKind(frame.host_kind);
          if (kind) this.setMachineKind(kind);
        }
        // The daemon also pushes the list, with no id, as one opens, settles or expires.
        if (frame.type === "approvals" && !frame.id && this.features.has(APPROVAL_FEATURE)) {
          this.emit({ type: "approvals", approvals: parseApprovals(frame.approvals) });
          return;
        }
        if (frame.type === "logins" && !frame.id && this.features.has(OPERATOR_LOGIN_FEATURE)) {
          this.emit({ type: "operator_logins", logins: parseOperatorLogins(frame.logins) });
          return;
        }
        const call = frame.id ? this.calls.get(frame.id) : undefined;
        if (call && frame.id) {
          this.calls.delete(frame.id);
          this.transcriptIds.delete(frame.id);
          this.linearIds.delete(frame.id);
          this.seatFileIds.delete(frame.id);
          this.imageReadIds.delete(frame.id);
          this.feedbackIds.delete(frame.id);
          this.pageStoreIds.delete(frame.id);
          call.resolve(frame);
        }
        return;
      }
      case "notify": {
        // An older daemon sends none, and one without the feature is not trusted to.
        const notify = this.features.has("notify") ? notifyOf(frame.notify) : null;
        if (notify) {
          const kept = this.features.has(NOTICE_LOG_FEATURE);
          this.emit({ type: "notify", notify, ...(kept && frame.replay ? { replay: true as const } : {}), ...(kept ? { kept: true as const } : {}) });
        }
        return;
      }
      case "notify_log": {
        if (!this.features.has(NOTIFY_LOG_FEATURE)) return;
        const pings = (frame.pings ?? []).map(notifyOf).filter((each): each is Notify => each !== null);
        this.emit({ type: "notify_log", pings, seen: (frame.seen ?? []).filter((id): id is string => typeof id === "string") });
        return;
      }
      case "notice_seen": {
        // The answer to this client's own mark, or the broadcast of another client's.
        if (this.features.has(NOTICE_LOG_FEATURE)) this.emit({ type: "notice_seen", unseen: (frame.unseen ?? []).map((each) => each.id).filter((id): id is string => typeof id === "string") });
        return;
      }
      case "staged":
        if (frame.session && frame.label && typeof frame.body === "string") this.emit({ type: "staged", session: frame.session, label: frame.label, body: frame.body, text: frame.text ?? "" });
        return;
      case "open_url":
        if (frame.session && frame.url) this.emit({ type: "open_url", session: frame.session, url: frame.url });
        return;
      case "media": {
        const item = frame.session ? decodeMedia(frame.session, frame.media) : null;
        if (item) this.emit(frame.focus === true ? { type: "media", item, focus: true } : { type: "media", item });
        return;
      }
      case "media_focus":
        if (frame.session && frame.media_id) this.emit({ type: "media_focus", session: frame.session, id: frame.media_id });
        return;
      case "media_closed":
        if (frame.session && frame.media_id) this.emit({ type: "media_closed", session: frame.session, id: frame.media_id });
        return;
      case "typing":
        this.setTyping(parseTyping(frame.typing));
        return;
      case "locked":
        // The socket closes next and redials into a locked welcome.
        this.relocked = true;
        this.holdProof(undefined);
        this.setTyping({ allowed: false, reason: "passkey_required" });
        return;
      case "size":
        if (frame.session && frame.rows && frame.cols) {
          this.tails.sized(frame.session, frame.rows, frame.cols);
          this.emit({ type: "size", sessionId: frame.session, rows: frame.rows, cols: frame.cols });
        }
        if (frame.session) this.drawHeld(frame.session);
        return;
      case "attached":
        // A host without pty-size sends no `size`, and the terminal fit itself first.
        if (frame.session && !this.ptySize) this.drawHeld(frame.session);
        return;
      case "roster":
        this.last.roles = { type: "roster", roles: parseRoster(frame.roster) };
        this.emit(this.last.roles);
        return;
      case "output":
        if (!frame.session || !frame.data) return;
        this.noteOutput(frame.session);
        {
          const noted = this.tails.note(frame.session, decode(frame.data), frame.offset);
          if (noted.reset) this.heldDraws.delete(frame.session);
          else this.drawHeld(frame.session);
          if (noted.reset) this.emit({ type: "output_reset", sessionId: frame.session });
          if (noted.data) this.emit({ type: "output", sessionId: frame.session, data: this.counted(frame.session, noted.data) });
        }
        return;
      case "message":
        if (frame.message) this.emit({ type: "message", message: toMessage(frame.message) });
        return;
      case "composed":
      case "compose_state":
        if (frame.id) this.composeIds.delete(frame.id);
        if (frame.send_id && frame.message) this.emit({ type: "composed", session: frame.session ?? "", sendId: frame.send_id, state: frame.message.state, ...(frame.message.reason ? { reason: frame.message.reason } : {}) });
        return;
      case "browser_state": {
        if (!frame.session) return;
        const next = toBrowserState(frame, this.browsers.get(frame.session));
        this.browsers.set(frame.session, next);
        this.emit({ type: "browser", browser: next });
        return;
      }
      case "browser_frame": {
        const next = frame.session ? withBrowserFrame(this.browsers.get(frame.session), frame, Date.now()) : null;
        if (!next) return;
        this.browsers.set(next.session, next);
        this.emit({ type: "browser", browser: next });
        return;
      }
      case "launched":
        if (frame.id) this.launches.delete(frame.id);
        this.emit({ type: "launch", role: frame.role ?? "", state: "started", text: `${frame.role} launched. It appears here once its session starts.` });
        return;
      case "closed": {
        const seat = frame.id ? this.closes.get(frame.id) : undefined;
        if (seat !== undefined && frame.id) {
          this.closes.delete(frame.id);
          this.emit({ type: "seat_closed", session: seat });
        }
        return;
      }
      case "reloaded": {
        const seat = frame.id ? this.reloads.get(frame.id) : undefined;
        if (seat !== undefined && frame.id) {
          this.reloads.delete(frame.id);
          this.emit({ type: "seat_reload", session: frame.session || seat, state: "reloaded", text: frame.text ?? "Reloaded." });
        }
        return;
      }
      case "reopened": {
        const seat = frame.id ? this.reopens.get(frame.id) : undefined;
        if (seat !== undefined && frame.id) {
          this.reopens.delete(frame.id);
          this.emit({ type: "seat_reopened", session: seat, role: frame.role ?? "" });
        }
        return;
      }
      case "notice_dismissed": {
        const asked = frame.id ? this.noticeDismisses.get(frame.id) : undefined;
        if (asked && frame.id) {
          this.noticeDismisses.delete(frame.id);
          this.emit({ type: "notice_dismissed", ...asked });
        }
        return;
      }
      case "dismissed": {
        const seat = frame.id ? this.dismisses.get(frame.id) : undefined;
        if (seat !== undefined && frame.id) {
          this.dismisses.delete(frame.id);
          this.emit({ type: "seat_dismissed", session: seat });
        }
        return;
      }
      case "error": {
        // Code 2: the answer does not fit the ask. Code 3: the ask is gone or settled.
        if (frame.id && this.focusIds.delete(frame.id)) {
          this.focusRefused = true;
          return;
        }
        const role = frame.id ? this.launches.get(frame.id) : undefined;
        const refused = refusalOf(frame);
        if (frame.reason === "unlock_refused" && this.channel) this.channel.refusals += 1;
        this.setTyping(refused);
        if (frame.id && this.draftReads.delete(frame.id)) return;
        if (frame.id && this.draftWrites.delete(frame.id)) {
          this.emit({ type: "draft_refused", text: refused ? typingNotice(refused) : (frame.error ?? "The daemon would not change the stashed draft.") });
          return;
        }
        // A refused dismissal goes over again at the next unlock, so nothing is said.
        if (frame.id && this.dismissWrites.delete(frame.id)) return this.emit({ type: "page_dismissals_refused" });
        const secretAsk = frame.id ? this.secretWrites.get(frame.id) : undefined;
        if (frame.id && secretAsk) {
          this.secretWrites.delete(frame.id);
          this.emit({ type: "secret_refused", id: secretAsk, text: refused ? typingNotice(refused) : (frame.error ?? "The daemon would not store the secret.") });
          return;
        }
        if (frame.id && this.noteWrites.delete(frame.id)) {
          this.emit({ type: "note_refused", text: refused ? typingNotice(refused) : `Not dismissed. ${frame.error ?? "The daemon would not put the note away."}` });
          return;
        }
        const pinWrite = frame.id ? this.pinWrites.get(frame.id) : undefined;
        if (pinWrite && frame.id) {
          this.pinWrites.delete(frame.id);
          // A refused merge says nothing: it is sent again on the next connection.
          this.emit(pinWrite === "pin" ? { type: "pin_refused", text: refused ? typingNotice(refused) : `Not pinned. ${frame.error ?? "The daemon would not change the pin."}` } : { type: "pins_merge_refused" });
          return;
        }
        if (frame.id && this.widgetWrites.delete(frame.id)) {
          this.emit({ type: "widget_refused", text: refused ? typingNotice(refused) : `Not removed. ${frame.error ?? "The daemon would not remove the widget."}` });
          return;
        }
        const closing = frame.id ? this.closes.get(frame.id) : undefined;
        if (closing !== undefined && frame.id) {
          this.closes.delete(frame.id);
          this.emit({ type: "seat_close_refused", session: closing, text: refused ? typingNotice(refused) : `Not closed. ${frame.error ?? "The daemon would not close it."}`, ...(frame.reason === "unpushed_work" ? { unpushed: true } : {}) });
          return;
        }
        const reloading = frame.id ? this.reloads.get(frame.id) : undefined;
        if (reloading !== undefined && frame.id) {
          this.reloads.delete(frame.id);
          this.emit({ type: "seat_reload", session: reloading, state: "refused", text: refused ? typingNotice(refused) : `Not reloaded. ${frame.error ?? "The daemon would not reload it."}` });
          return;
        }
        const reopening = frame.id ? this.reopens.get(frame.id) : undefined;
        if (reopening !== undefined && frame.id) {
          this.reopens.delete(frame.id);
          this.emit({ type: "seat_reopen_refused", session: reopening, text: refused ? typingNotice(refused) : `Not reopened. ${frame.error ?? "The daemon would not reopen it."}` });
          return;
        }
        const noticeAsked = frame.id ? this.noticeDismisses.get(frame.id) : undefined;
        if (noticeAsked && frame.id) {
          this.noticeDismisses.delete(frame.id);
          this.emit({ type: "notice_dismiss_refused", ...noticeAsked, text: refused ? typingNotice(refused) : `Not dismissed. ${frame.error ?? "The daemon would not close that warning."}` });
          return;
        }
        const dismissing = frame.id ? this.dismisses.get(frame.id) : undefined;
        if (dismissing !== undefined && frame.id) {
          this.dismisses.delete(frame.id);
          this.emit({ type: "seat_dismiss_refused", session: dismissing, text: refused ? typingNotice(refused) : `Not closed. ${frame.error ?? "The daemon would not take it off the list."}` });
          return;
        }
        // The lock shows the refusals it knows. Say any other in the daemon's words.
        const typedInto = frame.id ? this.inputIds.get(frame.id) : undefined;
        if (frame.id && typedInto !== undefined) {
          this.inputIds.delete(frame.id);
          // Only this answer proves a refusal. The lock a redial brings does not.
          if (refused) this.emit({ type: "input_locked", session: typedInto });
          else {
            this.emit({ type: "input_refused", text: `Not sent. ${frame.error ?? "The daemon did not take that input."}` });
            return;
          }
        }
        const composing = frame.id ? this.composeIds.get(frame.id) : undefined;
        if (frame.id && composing) {
          this.composeIds.delete(frame.id);
          // A lock is the daemon refusing it, so its words come back. Any other refusal
          // fails the send in the daemon's words, and a retry names a new id.
          if (refused) this.emit({ type: "input_locked", session: composing.session });
          else {
            const why = frame.error ?? "The daemon did not take that message.";
            this.emit({ type: "input_refused", text: `Not sent. ${why}` });
            this.emit({ type: "composed", session: composing.session, sendId: composing.sendId, state: "failed", reason: why });
            return;
          }
        }
        const call = frame.id ? this.calls.get(frame.id) : undefined;
        if (call && frame.id) {
          this.calls.delete(frame.id);
          const imageWords = refused ? null : imageRefusal(frame.reason);
          const fileWords = frame.id && this.fileIds.delete(frame.id) && !refused ? fileRefusal(frame.reason, this.fileMaxBytes) : null;
          if (fileWords) {
            call.reject(new Error(fileWords));
            return;
          }
          if (frame.id && this.pageStoreIds.delete(frame.id)) call.reject(new PageStoreRefused(typeof frame.reason === "string" ? frame.reason : "refused", pageStoreWords(frame), frame.retry_after));
          else if (frame.id && this.feedbackIds.delete(frame.id)) call.reject(new FeedbackRefused(feedbackRefusal(frame.reason) ?? frame.error ?? "The host refused the feedback.", typeof frame.reason === "string" ? frame.reason : undefined));
          else if (frame.id && this.transcriptIds.delete(frame.id) && typeof frame.reason === "string" && Object.hasOwn(REFUSALS, frame.reason)) call.reject(new TranscriptRefused(frame.reason));
          else if (frame.id && this.linearIds.delete(frame.id) && typeof frame.reason === "string" && LINEAR_REASONS.has(frame.reason)) call.reject(new LinearRefused(frame.reason, refusalWords(frame.reason)));
          else if (frame.id && this.seatFileIds.delete(frame.id) && isSeatFileRefusal(frame.reason)) call.reject(new SeatFileRefused(frame.reason));
          else if (frame.id && this.imageReadIds.delete(frame.id)) call.reject(new ImageReadRefused(typeof frame.reason === "string" ? frame.reason : ""));
          else if (frame.reason === "media_unknown") call.reject(new Error(mediaRefusal(frame.reason)));
          else if (frame.reason === RESUME_ENDED_REASON) call.reject(new ResumeEndedError());
          else if (frame.reason === KEY_UNKNOWN_REASON) call.reject(new DeviceKeyError(keyUnknown(), KEY_UNKNOWN_REASON));
          else if (imageWords) call.reject(new Error(imageWords));
          else call.reject(new Refusal(refused ? typingNotice(refused) : (frame.error ?? "The daemon refused the request."), refused?.allowed === false ? refused.reason : undefined));
          return;
        }
        const seat = frame.id ? this.pendingOpens.get(frame.id) : undefined;
        if (seat !== undefined && frame.id) {
          this.pendingOpens.delete(frame.id);
          this.emit({ type: "terminal_refused", label: seat, text: refused ? typingNotice(refused) : terminalRefusal(frame.reason, frame.error), ...(frame.reason === "remote_terminal" ? { unlock: true as const } : {}) });
          return;
        }
        if (role !== undefined && frame.id) {
          this.launches.delete(frame.id);
          this.emit({ type: "launch", role, state: "failed", text: refused ? typingNotice(refused) : launchRefusal(frame.code, frame.error) });
        } else if (!refused) {
          this.emit({ type: "notice", text: frame.error ?? "The daemon refused a request." });
        }
        return;
      }
    }
  }

  // A redial starts locked. A held proof asks the daemon to restore the unlock before
  // a button shows. Sent ahead of every other frame, which the daemon takes in order.
  private resumeUnlock(typing: Typing | null): void {
    if (!this.resumeToken) return;
    if (!this.features.has(RESUME_FEATURE)) {
      this.holdProof(undefined);
      return;
    }
    if (!typing || typing.allowed || typing.reason !== "passkey_required") return;
    const token = this.resumeToken;
    this.emit({ type: "resume", state: "resuming" });
    this.exchange({ type: "resume", resume: token }).then(
      // The reply names the next proof, which the receive path holds. Typing comes
      // back on a frame of its own, so the lock shows no button in between (COI-4029).
      () => this.whenTyping(() => this.emit({ type: "resume", state: null })),
      (error: unknown) => {
        const ended = error instanceof ResumeEndedError;
        if (ended) this.holdProof(undefined);
        this.emit({ type: "resume", state: ended ? "ended" : null });
      },
    );
  }

  /** Asks accounts for a token and sends it in an `unlock` frame. */
  private async unlockChannel(): Promise<void> {
    const via = this.via;
    const channel = this.channel;
    const socket = this.socket;
    if (!via || !channel) return;
    let token: string;
    try {
      token = await via.unlock(channel.daemonId, channel.nonce);
    } catch (error) {
      if (socket !== this.socket) return;
      this.setTyping({ allowed: false, reason: "unlock_failed" });
      this.emit({ type: "notice", text: `Accounts did not unlock this connection. ${error instanceof Error ? error.message : ""}`.trim() });
      return;
    }
    // A token is for one channel, so it is never sent down the socket that replaced it.
    if (socket !== this.socket || !this.open || this.channel !== channel) return;
    this.request({ type: "unlock", unlock_token: token, client_kind: unlockClientKind() });
  }

  /** Ends this unlock now, which hides the host until its person unlocks again. */
  lock(): void {
    this.request({ type: "lock" });
  }

  /** Unlocks again with a fresh token. Near the nonce limit it redials for a new one. */
  unlockAgain(): void {
    const channel = this.channel;
    if (!this.via || !channel || !this.open) return;
    if (channel.refusals >= UNLOCK_RETRIES) {
      closeAs(this.socket, "redialing for a new unlock nonce");
      return;
    }
    void this.unlockChannel();
  }

  // What this device saw while away goes to the daemon log, and is dropped once taken.
  private postConnLog(): void {
    // One post at a time, or the daemon logs the same entries twice.
    if (this.postingConnLog) return;
    const batch = takeConnLog();
    if (batch.entries.length === 0) return;
    this.postingConnLog = true;
    const done = () => (this.postingConnLog = false);
    this.exchange({ type: "conn_log", conn_log: batch.entries }).then(() => (done(), batch.settle()), done);
  }

  // A state seen on a live link would otherwise wait for the next reconnect.
  private postConnLogSoon(): void {
    clearTimeout(this.shownTimer);
    this.shownTimer = setTimeout(() => {
      if (this.open && this.features.has(CONN_LOG_FEATURE)) this.postConnLog();
    }, 500);
  }

  // Runs `then` once typing is allowed, at the latest after RESUME_SETTLE_MS.
  private whenTyping(then: () => void): void {
    if (this.last.typing?.allowed) return then();
    clearTimeout(this.typingWait?.timer);
    const wait = { then, timer: setTimeout(() => this.settleTyping(wait), RESUME_SETTLE_MS) };
    this.typingWait = wait;
  }

  private typingWait?: { then: () => void; timer: ReturnType<typeof setTimeout> };

  private settleTyping(wait = this.typingWait): void {
    if (!wait || wait !== this.typingWait) return;
    clearTimeout(wait.timer);
    this.typingWait = undefined;
    wait.then();
  }

  private setTyping(typing: Typing | null): void {
    if (!typing) return;
    const could = this.last.typing?.allowed === true;
    this.last.typing = keepStanding(typing, this.last.typing);
    // Allowed before the event, so the lock and the resume clear in one paint.
    if (this.last.typing.allowed) {
      this.relocked = false;
      this.settleTyping();
    }
    this.emit({ type: "typing", typing: this.last.typing });
    // A client that may not type is refused the media channel, so ask again.
    if (!could && this.last.typing.allowed && this.features.has("media")) this.request({ type: "subscribe", channel: "media" });
    if (!could && this.last.typing.allowed) this.readDrafts();
  }

  // A listener that throws must not keep the others, a terminal included, from the frame.
  private emit(event: HostEvent): void {
    recordState(event);
    for (const listener of this.listeners) safely("a host listener", () => listener(event));
  }
}

/** The connection states a person sees, for the daemon log. See conn-log.ts. */
function recordState(event: HostEvent): void {
  const at = Date.now();
  if (event.type === "reconnecting" && event.retryAt !== null) recordConn({ at, event: "state", state: `reconnecting, attempt ${event.attempt}` });
  else if (event.type === "reconnected" || event.type === "resting") recordConn({ at, event: "state", state: event.type });
  else if (event.type === "closed") recordConn({ at, event: "state", state: `closed: ${event.reason}` });
  else if (event.type === "input_unconfirmed") recordConn({ at, event: "state", state: "input unconfirmed" });
}

/** The welcome's placement weight, absent from a daemon that predates it. */
export function placementOf(frame: Frame): number | undefined {
  return frame.features?.includes("placement") && typeof frame.placement === "number" && Number.isInteger(frame.placement) ? frame.placement : undefined;
}

/** The welcome's machine, absent when a daemon predates it or cannot tell (COI-5053). */
export function nodeOf(frame: Frame): HostNode | undefined {
  return typeof frame.node === "string" && frame.node ? { key: frame.node, contained: frame.contained === true } : undefined;
}

/** The welcome's seat limit, a positive whole number, else undefined (COI-4110). */
export function seatLimitOf(frame: Frame): number | undefined {
  return typeof frame.seat_limit === "number" && Number.isInteger(frame.seat_limit) && frame.seat_limit > 0 ? frame.seat_limit : undefined;
}

/** One list on its own socket, closed once answered. It gets the dial's budget: at 1s
 * latency the round trip takes over 4s (COI-3989). */
function askList(url: string, list: Record<string, unknown>, timeoutMs: number, onWelcome?: (frame: Frame) => void): Promise<Frame> {
  return askOnce(url, { type: "list", id: "probe", ...list }, "sessions", timeoutMs, onWelcome);
}

/** Asks accounts for the one-use token a brokered welcome's nonce takes. */
export type UnlockAsk = (daemonId: string, nonce: string) => Promise<string>;

/** One request on its own short socket, answered by the first frame of `reply`.
 * With `unlock`, a brokered welcome is answered first: a locked one reads nothing. */
function askOnce(url: string, request: Record<string, unknown>, reply: string, timeoutMs: number, onWelcome?: (frame: Frame) => void, unlock?: UnlockAsk): Promise<Frame> {
  return new Promise((resolve, reject) => {
    const socket = new WebSocket(url);
    const openedAt = Date.now();
    trackSocket(socket, "probe", url, openedAt);
    const timer = setTimeout(() => finish(new Error("no answer")), timeoutMs);
    let settled = false;
    let failed = false;
    let unlocking = false;
    function finish(result: Frame | Error): void {
      // Closing a socket still connecting can raise `error`, which calls this again.
      if (settled) return;
      settled = true;
      failed = result instanceof Error;
      clearTimeout(timer);
      if (result instanceof Error) closeAs(socket, `probe: ${result.message} within ${timeoutMs / 1000}s`);
      else socket.close();
      if (result instanceof Error) reject(result);
      else resolve(result);
    }
    // A brokered channel starts locked, so the account's token opens it first.
    function openThenAsk(frame: Frame): void {
      const offer = frame.unlock;
      if (!unlock || !offer?.daemon_id || !offer.nonce || !frame.features?.includes(UNLOCK_FEATURE)) {
        if (unlock) socket.send(JSON.stringify(request));
        return;
      }
      unlocking = true;
      unlock(offer.daemon_id, offer.nonce).then(
        (token) => {
          if (!settled) socket.send(JSON.stringify({ type: "unlock", unlock_token: token, client_kind: unlockClientKind() }));
        },
        (error: unknown) => finish(new Refusal(error instanceof Error ? error.message : "accounts did not unlock this machine", "unlock_failed")),
      );
    }
    // An answered probe is routine and the daemon logs it, so only a failure is kept.
    socket.addEventListener("close", (event) => {
      if (!settled || failed) recordClose(socket, "probe", url, openedAt, event);
    });
    // The list goes behind the hello: the daemon answers in order, and a slow link saves
    // a round trip (COI-4033). An unlocking probe waits for the welcome's offer.
    socket.addEventListener("open", () => {
      socket.send(JSON.stringify({ type: "hello", format: FORMAT, socket: "probe" }));
      if (!unlock) socket.send(JSON.stringify(request));
    });
    socket.addEventListener("error", () => finish(new Error("no answer")));
    socket.addEventListener("message", (event) => {
      const frame = JSON.parse(String(event.data)) as Frame;
      if (frame.type === "welcome") {
        if (frame.error) finish(new Error(frame.error));
        else {
          onWelcome?.(frame);
          openThenAsk(frame);
        }
      } else if (frame.type === reply) finish(frame);
      else if (frame.type === "typing" && unlocking) {
        const standing = parseTyping(frame.typing);
        unlocking = false;
        if (standing?.allowed) socket.send(JSON.stringify(request));
        else finish(new Refusal("This machine is locked.", standing?.allowed === false ? standing.reason : "passkey_required"));
      } else if (frame.type === "error") finish(refusalOf(frame) ? new Refusal(frame.error ?? "refused", String(frame.reason)) : new Error(frame.error ?? "refused"));
    });
  });
}

/** Whether the daemon keeps this hosted page, which a locked device may ask (COI-5509).
 * A daemon too old to say rejects. */
export function askForPage(url: string, page: string, timeoutMs = DIAL_TIMEOUT_MS, unlock?: UnlockAsk): Promise<{ held: boolean; removed: boolean }> {
  return askOnce(url, { type: "page_find", id: "probe", page_id: page }, "page_found", timeoutMs, undefined, unlock).then((frame) => ({ held: frame.held === true, removed: frame.gone === true }));
}

/** A daemon that predates `push_status`, told apart from one that failed. */
export class PushStatusUnsupported extends Error {
  constructor() {
    super("This host is on a build that predates push status. It shows here after its next update.");
  }
}

/** One push request on its own socket. A welcome without `push-status` ends it at once,
 * since that daemon would only answer an error for a frame it does not know. */
async function askPush(url: string, request: Record<string, unknown>, reply: string, timeoutMs: number, unlock?: UnlockAsk): Promise<Frame> {
  let listed: boolean | null = null;
  try {
    return await askOnce(url, request, reply, timeoutMs, (welcome) => (listed = welcome.features?.includes(PUSH_STATUS_FEATURE) === true), unlock);
  } catch (error) {
    // A daemon that lacks the frame answers an error, and only its welcome says why.
    if (listed === false) throw new PushStatusUnsupported();
    throw error;
  }
}

/** What one host's push legs hold, read on a short socket, so a host this page is not
 * attached to can be asked. A locked device may read it. */
export async function askPushStatus(url: string, timeoutMs = DIAL_TIMEOUT_MS, unlock?: UnlockAsk): Promise<PushStatus> {
  const frame = await askPush(url, { type: "push_status", id: "probe" }, "push_status", timeoutMs, unlock);
  const status = frame.push_status;
  if (!status) throw new Error("The host sent no push status.");
  const at = status.last_ok ? Date.parse(status.last_ok) : Number.NaN;
  return { webPush: status.web_push === true, subscriptions: status.subscriptions ?? 0, lastOk: Number.isNaN(at) ? null : at, broker: status.broker ?? "off", questionText: status.question_text === true };
}

/** Sends one real test push through a host and reports each leg. It aims an alert at the
 * person's devices, so a locked remote device is refused until it unlocks. */
export async function askPushTest(url: string, unlock?: UnlockAsk): Promise<PushTestResult> {
  // A test waits for the push services, which the daemon gives three seconds.
  const frame = await askPush(url, { type: "push_test", id: "probe" }, "push_tested", DIAL_TIMEOUT_MS + 5000, unlock);
  return { broker: frame.broker ?? "off", push: { state: frame.push_leg?.state ?? "disabled", tried: frame.push_leg?.tried ?? 0, accepted: frame.push_leg?.accepted ?? 0 } };
}

/** The `push_*` subscribe frames for a host this page is not attached to, each on its own
 * socket. Through a broker each one opens with the account's unlock. */
export function oneShotPushChannel(url: string, unlock?: UnlockAsk): PushChannel {
  const ask = (request: Record<string, unknown>, reply: string) => askOnce(url, { id: "probe", ...request }, reply, DIAL_TIMEOUT_MS, undefined, unlock);
  return {
    key: async () => {
      const { key } = await ask({ type: "push_key" }, "push_key");
      if (!key) throw new Error("The daemon sent no push key.");
      return key;
    },
    subscribe: async (push) => void (await ask({ type: "push_subscribe", push }, "push_subscribed")),
    unsubscribe: async (endpoint) => void (await ask({ type: "push_unsubscribe", push: { endpoint } }, "push_unsubscribed")),
  };
}

/** One round trip to learn whether a daemon answers and how many sessions it holds. */
export function probe(url = DEFAULT_DAEMON_URL, timeoutMs = DIAL_TIMEOUT_MS, onKind?: (kind: MachineKind | undefined) => void, onPlacement?: (weight: number | undefined) => void, onSeatLimit?: (limit: number | undefined) => void, onDaemon?: (id: string | undefined, node: HostNode | undefined) => void, onSeats?: (seats: Session[]) => void): Promise<number> {
  // The welcome names the kind, so a host not attached still shows one.
  const welcomed = (frame: Frame): void => {
    onKind?.(frame.features?.includes(HOST_KIND_FEATURE) ? parseMachineKind(frame.host_kind) : undefined);
    onPlacement?.(placementOf(frame));
    onSeatLimit?.(seatLimitOf(frame));
    onDaemon?.(typeof frame.daemon_id === "string" && frame.daemon_id ? frame.daemon_id : undefined, nodeOf(frame));
  };
  return askList(url, {}, timeoutMs, welcomed).then((frame) => {
    onSeats?.(seatsIn(frame));
    return frame.sessions?.length ?? 0;
  });
}

/** Rows for a host this page is not attached to, so busy is the screen's word. */
function seatsIn(frame: Frame): Session[] {
  const at = Date.now();
  return (frame.sessions ?? []).map((view) => toSession(view, view.state === "busy", quietSince(view.quiet_seconds, at, undefined), at));
}

/** A broker-reached host has no probe, so its seats are asked for on a ticket. */
export function listSeats(url: string, timeoutMs = DIAL_TIMEOUT_MS, onNode?: (node: HostNode | undefined) => void, unlock?: UnlockAsk): Promise<Session[]> {
  return askOnce(url, { type: "list", id: "probe" }, "sessions", timeoutMs, (frame) => onNode?.(nodeOf(frame)), unlock).then(seatsIn);
}

// Its own short socket: the daemon answers one socket's frames in order, and a list that
// waits on a slow peer would hold up the typing queued behind it.
function listLinked(url: string): Promise<LinkedSeat[]> {
  return askList(url, { mesh: true }, DIAL_TIMEOUT_MS).then((frame) =>
    (frame.remote ?? []).map((seat) => ({ id: seat.to, host: seat.host, role: seat.role, identity: seat.identity, state: seat.state ?? "" })),
  );
}
