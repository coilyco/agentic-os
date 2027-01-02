// The client's view of a host. `DaemonHost` maps aterm.daemon.v1 onto it,
// and `MockHost` scripts it for `just dev`. Why: the architecture reference.
import type { Source } from "./attach";
import type { SeatFileChannel } from "./seat-files";
import type { PreviewChannel } from "./link-preview";
import type { UsageLimit } from "./usage-limit";
import type { SeatSearchResult, TranscriptReply, TranscriptSearchReply } from "./transcript";
import type { MediaItem } from "./media";
import type { KeyStatus } from "./device-key";
import type { Approval } from "./approvals";
import type { OperatorLogin } from "./operator-logins";
import type { ToolResult, View } from "./mcp-apps";
import type { ResumeState } from "./resume";
import type { Role } from "./roster";
import type { Layer } from "./reach";
import type { Activity } from "./seat-activity";
import type { InputKind, SharedBrowser } from "./screencast";
import type { ListedTerminal } from "./terminals";
import type { Pins } from "./pins";
import type { Widget } from "./widgets";
import type { SeatHints } from "./slash";
import type { Typing } from "./typing";
import type { MachineKind } from "./machine-kind";
import type { LinkChannel } from "./link-refs";
import type { LinearChannel } from "./linear";

export type HostKind = "daemon" | "mock";

export type HostStatus =
  | { kind: "checking" }
  // A host the broker lists has no probe, so no count until it is attached.
  | { kind: "online"; sessionCount: number | null }
  | { kind: "unreachable"; reason: string; layer?: Layer };

export interface Host {
  id: string;
  label: string;
  address: string;
  kind: HostKind;
  status: HostStatus;
  /** Found by a tailnet daemon, not typed here. Not stored until saved. */
  found?: boolean;
  /** It answered this page load: silence is a restart, and no listing change drops it. */
  answered?: boolean;
  /** The daemon's own id from its welcome, so two routes to it read as one (COI-4788). */
  daemonId?: string;
  /** The machine its welcome says it runs on. Two daemons may share one (COI-5053). */
  node?: HostNode;
  /** Listed by the broker for the signed-in account, and reached through it. */
  brokered?: { daemonId: string; substrate: string };
  /** Personal, ephemeral or durable, as the daemon, a peer or the broker last said. */
  machineKind?: MachineKind;
  /** The daemon's own listener, when it answered before Serve (COI-4031). Not stored. */
  dial?: string;
  /** What it last listed while not attached, and whether that ask failed (COI-4933). */
  seats?: Session[];
  seatsFailed?: boolean;
  /** The daemon refused the ask because it is locked, which a person's unlock ends. */
  seatsLocked?: boolean;
  /** The daemon's weight for a seat started with no host, from its welcome. */
  placement?: number;
  /** The daemon's seat limit, from its welcome, absent for none (COI-4110). */
  seatLimit?: number;
}

/** A machine's key, and whether this daemon runs in a container on it. */
export interface HostNode {
  key: string;
  contained: boolean;
}

/** The attached host's link: live, lost and being redialed, or just back. */
export type Link =
  | { state: "live" }
  | { state: "reconnecting"; attempt: number; retryAt: number | null }
  // The hour of automatic tries is spent. A return to the page, or Retry, dials again.
  | { state: "resting" }
  | { state: "restored" };

export type SessionState = "idle" | "working" | "failed";

export type ReloadState = "reloading" | "reloaded" | "refused";

/** The daemon detector's reading. Unknown is a screen with no signature. */
export type TuiState = "starting" | "idle" | "busy" | "choice" | "permission" | "mcp_menu" | "resume_picker" | "login" | "update_prompt" | "unknown";

/** How full a seat's context is, from whichever source its harness has. */
export interface ContextReading {
  tokens: number;
  /** The model's window, only where the source knows it. A percent needs it. */
  window?: number;
  /** Where the daemon read it: `claude` or `codex` transcript, or `proxy`. */
  source: string;
}

/** A seat's harness settings. A field the daemon could not read is absent. */
export interface HarnessSettings {
  mode?: string;
  model?: string;
  effort?: string;
}

/** A wake the daemon holds for a seat. `note` is the first line of what it will read. */
export interface SeatTimer {
  id: string;
  due: number;
  note: string;
}

export interface Session {
  id: string;
  role: string;
  /** Whether the seat's daemon holds it pinned, from a `list` reply (COI-6559). */
  pinned?: boolean;
  seat: string;
  identity: string;
  /** The daemon's own name, set when `identity` carries an ordinal (COI-4736). */
  given?: string;
  state: SessionState;
  pending: number;
  drafting: boolean;
  /** The program asked for bracketed paste, so text should arrive as one paste. */
  paste: boolean;
  /** Startup steps agent-compose launched without, named as the daemon names them. */
  degraded: string[];
  /** Absent until a source has read one, and from a daemon that predates it. */
  context?: ContextReading;
  /** Its last turn stopped on its plan's usage limit. Absent while it can run. */
  limit?: UsageLimit;
  /** The person's switch: resume itself once its limit is over. Off by default. */
  autoResume?: boolean;
  /** First line of its last finished reply. Absent until read or from an old daemon. */
  lastReply?: string;
  harness?: HarnessSettings;
  /** Pending timers, soonest first. */
  timers?: SeatTimer[];
  /** When that reply ended, in ms. Absent from a daemon without `last-reply`. */
  lastReplyAt?: number;
  /** When it last wrote, in ms. Absent from a daemon that predates `quiet_seconds`. */
  quietSince?: number;
  /** When the daemon first saw its present state, in ms. Absent from an old daemon. */
  stateSince?: number;
  /** What the seat says it is doing, and when it set that. Absent until it sets one. */
  activity?: Activity;
  /** Not yet ready for input, so its terminal may have nothing to draw. */
  starting?: boolean;
  /** What the daemon read off the screen. `state` above also folds in recent output. */
  screen?: "starting" | "busy" | "idle" | "prompt";
  /** The detector's finer reading (COI-3788). Absent from a daemon that predates it. */
  tui?: TuiState;
  /** How it was launched: in a terminal window, or with none. Absent is unknown. */
  origin?: "window" | "headless";
  /** Background tasks the seat has running. Absent from a daemon without the field. */
  background?: number;
  /** Warnings its harness printed, open until dismissed or cleared (COI-4107). */
  notices?: HarnessNotice[];
  /** Names this session and not its name, which is reused. Close takes `name@ref`. */
  ref?: string;
  failure?: string;
}

/** One warning a harness printed, and when the daemon first saw it, in ms. */
export interface HarnessNotice {
  text: string;
  since: number;
}

export type LaunchState = "starting" | "started" | "failed";

export type MessageState = "queued" | "held" | "launching" | "delivered" | "failed";

export interface PeerMessage {
  id: string;
  from: { role: string; identity: string };
  target: string;
  session: string | null;
  state: MessageState;
  reason: string | null;
  /** What the sender wrote. Absent from a daemon that does not send it (COI-3362). */
  text?: string | null;
  /** The host sent only the head of a longer message. */
  textCut?: boolean;
}

/** A seat's `ask_choice` call, waiting on a person. */
export interface Ask {
  id: string;
  session: string;
  header: string;
  question: string;
  /** The seat sends recommended options first (COI-5008). */
  options: { label: string; description: string; preview?: string; recommended?: boolean }[];
  allowOther: boolean;
  multi: boolean;
  /** Which question of a multi-question call this is, from 1. */
  position?: number;
  total?: number;
  /** A worker's question relayed to a director, so `session` is the asker (COI-3241). */
  relay?: boolean;
  /** The session whose pane shows the card. Absent when no director was up. */
  cardSeat?: string;
}

export type AskOutcome = "answered" | "cancelled" | "timed_out";

/** A page a seat put on Kai's desk (COI-3329), with the source it was published from. */
export interface SeatArtifact {
  id: string;
  /** The posting seat. It stays after the seat ends, so see `seatEnded`. */
  session: string;
  title: string;
  /** A page this host keeps, with a store, or a claude.ai one. Unsent is claude.ai. */
  origin: "treehouse" | "claude.ai";
  /** The claude.ai address, which the reader links out to. Empty for a hosted page. */
  url: string;
  /** The source file the daemon read, drawn in a sandbox. Empty if none came. */
  html: string;
  standing: boolean;
  waiting: boolean;
  seatEnded: boolean;
  /** The store rev, from `store_rev` then `page_store_changed`. Above 0: a write. */
  storeRev?: number;
  /** When added or last replaced, and when its seat ended. Older daemons send neither. */
  updatedAt?: number;
  endedAt?: number;
}

/** The newest decision about one page: put away, or brought back (COI-4804). */
export interface PageDecision {
  pageId: string;
  at: number;
  dismissed: boolean;
}

/** A short message a seat left for the person, kept until it is dismissed (COI-5213). */
export interface Note {
  id: string;
  session: string;
  role: string;
  identity: string;
  text: string;
  at: number;
}

/** A seat's request for a secret, which the daemon stores and never shows the seat. */
export interface SecretAsk {
  id: string;
  session: string;
  from: string;
  path: string;
  note: string;
  at: number;
}

/** An unsent draft the daemon stashed out of a seat's box (COI-5489). */
export interface StashedDraft {
  id: string;
  session: string;
  /** Tells the seat from a later one under the same name. */
  ref: string;
  role: string;
  identity: string;
  /** The seat that stashed it, "auto", or "operator". */
  by: string;
  text: string;
  typedAt: number;
  stashedAt: number;
  /** The person put the line about it away. */
  seen: boolean;
}

/** One key of a hosted page's store. A null value is a deletion. */
export interface PageStoreEntry {
  key: string;
  value: unknown;
  rev: number;
  updatedAt: string;
  by: "person" | "seat";
}

/** A store read. `full` means every key is here, and anything else held is gone. */
export interface PageStoreRead {
  rev: number;
  entries: PageStoreEntry[];
  full: boolean;
}

/** A durable host's page stores, behind its `page-store` feature. */
/** What a daemon counted of one page: opens by a person, and the time of the last. */
export interface PageViewCount {
  views: number;
  lastViewed?: string;
}

export interface PageViewChannel {
  /** Reports a page the person opened. The daemon counts it once a minute at most. */
  opened(page: string): Promise<PageViewCount>;
  /** Every page the daemon counts, to mark the unopened ones. */
  counts(): Promise<Record<string, PageViewCount>>;
}

export interface PageStoreChannel {
  read(artifactId: string, sinceRev?: number): Promise<PageStoreRead>;
  /** A null value deletes. Rejects with PageStoreRefused. */
  write(artifactId: string, key: string, value: unknown): Promise<{ rev: number }>;
}

/** What the daemon sends for a coordinator seat's ping. Web Push has the same words. */
export interface Notify {
  id: string;
  session: string;
  role: string;
  identity: string;
  title: string;
  body: string;
  at: number;
  /** The Treehouse page a tap opens, in place of the seat. */
  page?: string;
  /** The ping asks something of Kai: a question, a waiting page, a gate (COI-6416). */
  needs?: true;
  /** When it needs her by, epoch ms. Only with `needs`. */
  deadline?: number;
  /** The record the ping is about, an https address. */
  link?: string;
  /** The daemon sent no push for it, so this client does not chime or raise a notice. */
  quiet?: true;
}

export type HostEvent =
  | { type: "roster"; roles: Role[] }
  | { type: "sessions"; sessions: Session[] }
  | { type: "output"; sessionId: string; data: string | Uint8Array }
  // What was drawn does not join what comes next, so the screen is cleared first.
  | { type: "output_reset"; sessionId: string }
  | { type: "message"; message: PeerMessage }
  | { type: "notice"; text: string }
  // A seat asked to open a page. Its name is the label, and the daemon names no pane.
  | { type: "open_url"; session: string; url: string }
  // A staged command: `label` is the seat, `session` the shell beside it (COI-3306).
  | { type: "staged"; session: string; label: string; body: string; text: string }
  // `focus`: the seat asked to bring the item up (COI-3895). A replay never carries it.
  | { type: "media"; item: MediaItem; focus?: boolean }
  | { type: "media_focus"; session: string; id: string }
  | { type: "media_closed"; session: string; id: string }
  // The coordinator seat pinged Kai with its notify tool (COI-3517). Played once per id.
  // `replay`: a held notice sent again, silently. `kept`: held until seen (COI-6389).
  | { type: "notify"; notify: Notify; replay?: true; kept?: true }
  // What a daemon still holds unseen, after any client marked one seen.
  | { type: "notice_seen"; unseen: string[] }
  // The daemon keeps notices, so what a person puts away is owed to it.
  | { type: "notice_log" }
  // Every ping the daemon kept, newest first, and the ids cleared (COI-6416).
  | { type: "notify_log"; pings: Notify[]; seen: string[] }
  // Typed input not taken for a reason the lock does not show, or lost to a dead socket.
  | { type: "input_refused"; text: string }
  // The daemon answered this seat's input with its lock, so it did not land (COI-4409).
  | { type: "input_locked"; session: string }
  // The link dropped before the host confirmed a seat's input from `since` on (COI-3987).
  | { type: "input_unconfirmed"; session: string; since: number }
  // The host holds a composer send, or says where it stands later (COI-4414).
  | { type: "composed"; session: string; sendId: string; state: MessageState; reason?: string }
  // The link died before the host's receipt for this send, so it may not hold it.
  | { type: "compose_lost"; session: string; sendId: string }
  | { type: "ask"; ask: Ask }
  | { type: "asked"; id: string; outcome: AskOutcome; picks?: number[]; text?: string }
  | { type: "artifact"; artifact: SeatArtifact }
  | { type: "artifact_update"; id: string; waiting?: boolean; seatEnded?: boolean; endedAt?: number }
  // The daemon's whole set of dismissals. `own` is the page this client just decided.
  | { type: "page_dismissals"; dismissals: PageDecision[]; own?: string }
  | { type: "page_dismissals_refused" }
  // The daemon's whole set of notes, newest first.
  | { type: "notes"; notes: Note[] }
  | { type: "note_refused"; text: string }
  | { type: "secret_ask"; ask: SecretAsk }
  | { type: "secret_settled"; id: string }
  | { type: "secret_refused"; id: string; text: string }
  // The daemon's whole stash, newest first.
  | { type: "drafts"; drafts: StashedDraft[] }
  | { type: "draft_refused"; text: string }
  | { type: "artifact_closed"; id: string }
  // A seat asked to bring one of its pages up (COI-3905). `session` is the page's owner.
  | { type: "artifact_focus"; session: string; id: string }
  | { type: "page_store_changed"; id: string; rev: number; entries: PageStoreEntry[] }
  | { type: "seat_closed"; session: string }
  /** `unpushed`: work on no remote, so a forced close is the person's call. */
  | { type: "seat_close_refused"; session: string; text: string; unpushed?: boolean }
  | { type: "seat_reopened"; session: string; role: string }
  | { type: "seat_reopen_refused"; session: string; text: string }
  // The pending approvals, pushed when one opens, settles or expires (COI-3960).
  | { type: "approvals"; approvals: Approval[] }
  // The host's AWS and gcloud logins, pushed as one moves (COI-4701).
  | { type: "operator_logins"; logins: OperatorLogin[] }
  // A dead seat taken off the list for good, or refused (COI-4008).
  | { type: "seat_dismissed"; session: string }
  | { type: "seat_dismiss_refused"; session: string; text: string }
  // A harness warning closed, or the refusal in the daemon's words (COI-4116).
  | { type: "notice_dismissed"; session: string; notice: string }
  | { type: "notice_dismiss_refused"; session: string; notice: string; text: string }
  // A reload asked for, done, or refused, in the daemon's words (COI-3787).
  | { type: "seat_reload"; session: string; state: ReloadState; text: string }
  | { type: "launch"; role: string; state: LaunchState; text: string }
  | { type: "typing"; typing: Typing }
  | { type: "closed"; reason: string }
  // The daemon stopped. `retryAt` is the next dial's time, null while one is out.
  | { type: "reconnecting"; attempt: number; retryAt: number | null }
  // The hour of tries ended with no answer. Nothing is scheduled until a wake or Retry.
  | { type: "resting" }
  // It answered again. `newerBuild` means it is not the build that served this page.
  | { type: "reconnected"; newerBuild: boolean }
  // A held unlock proof is out (`resuming`), the daemon said it ended, or neither (null).
  | { type: "resume"; state: ResumeState | null }
  | { type: "view"; view: View }
  | { type: "view_update"; id: string; toolResult?: ToolResult; cancelled?: string }
  | { type: "view_closed"; id: string }
  | { type: "browser"; browser: SharedBrowser }
  // `webPush` is only ever true: a daemon without it sends the event as it always did.
  | { type: "features"; terminals: boolean; pageDismissals?: true; notes?: true; webPush?: true; feedback?: true; daemonVersion?: string }
  // Whether this daemon runs a passkey ceremony. Apart from `features`, which tests pin.
  | { type: "passkey"; available: boolean }
  // Whether the daemon lists `device-key`. The page also needs the app's plugin.
  | { type: "device_key"; available: boolean }
  // The attached host's kind. Null from a daemon without `host-kind`, which sets none.
  | { type: "machine_kind"; kind: MachineKind | null }
  | { type: "node"; node: HostNode | undefined }
  // The PTY's effective size, which a client sets its terminal to exactly.
  | { type: "size"; sessionId: string; rows: number; cols: number }
  | { type: "terminals"; terminals: ListedTerminal[] }
  // Seats whose holder died, newest first, each reopenable (COI-3799).
  | { type: "dead_seats"; seats: DeadSeat[] }
  /** The daemon's one set of pins, which every client shares (COI-3917). */
  | { type: "pins"; pins: Pins }
  | { type: "pin_refused"; text: string }
  | { type: "pins_merge_refused" }
  /** Every widget this daemon holds (its `widgets` feature, COI-4938). */
  | { type: "widgets"; widgets: Widget[] }
  | { type: "widget_refused"; text: string }
  | { type: "terminal_opened"; label: string; id: string }
  | { type: "terminal_exit"; id: string; code: number }
  | { type: "terminal_refused"; label: string; text: string; unlock?: true };

/** MCP Apps views. Only a daemon that forwards them has this. */
export interface ViewChannel {
  call(viewId: string, method: "tools/call" | "resources/read", params: Record<string, unknown>): Promise<unknown>;
  close(viewId: string): void;
}

/** The seat's shared browser. Only a daemon that streams one has this. */
export interface BrowserChannel {
  /** `size` is the pane in CSS pixels, which bounds the screencast the host sends. */
  watch(sessionId: string, size?: { width: number; height: number }): void;
  unwatch(sessionId: string): void;
  /** `force` takes control from another screen that holds it. */
  control(sessionId: string, take: boolean, force?: boolean): void;
  input(sessionId: string, kind: InputKind, params: Record<string, unknown>): void;
  navigate(sessionId: string, url: string): void;
  /** Ends the seat's page, on a host listing `browser-close` (COI-3820). */
  close?(sessionId: string): void;
}

/** Plain shells beside a seat (COI-2498). Only a daemon with that kind has this. */
export interface TerminalChannel {
  /** `label` is the seat's session name, which the host echoes back in its list. */
  open(label: string): void;
  close(id: string): void;
}

/** A seat's whole last reply. The session view carries only its first line (COI-3253). */
export interface LastReplyChannel {
  /** Resolves the text. `truncated` says the host cut it. Rejects in words. */
  fetch(sessionId: string): Promise<{ text: string; truncated: boolean }>;
}

/** A seat's transcript (COI-3532). Only a host listing `transcript` has one. */
export interface TranscriptChannel {
  /** Newest page first, or what came `since` a cursor. Rejects with TranscriptRefused. */
  read(sessionId: string, options?: { limit?: number; before?: string; since?: string }): Promise<TranscriptReply>;
  /** A phrase's matches in the whole transcript, on a `transcript_search` host. */
  search?(sessionId: string, query: string): Promise<TranscriptSearchReply>;
  /** Every live seat's matches, on a host listing `transcript_search_all`. */
  searchAll?(query: string): Promise<SeatSearchResult[]>;
}

/** Files a seat shares (COI-3458). Only a host whose welcome lists `media` has one. */
export interface MediaChannel {
  /** The whole file, in chunks. `onProgress` gets the bytes so far. Rejects in words. */
  read(item: MediaItem, onProgress?: (bytes: number) => void): Promise<Blob>;
}

/** Images for a seat (COI-3240). No daemon has one yet (COI-3239). */
export interface ImageChannel {
  /** The host's own limit in bytes, so the client never guesses one. */
  maxBytes: number;
  /** Puts the image on the seat's host and resolves its path. Rejects in words. */
  upload(sessionId: string, image: Blob): Promise<string>;
  /** A sent image by its upload path, a thumbnail unless `full`. Needs `image-thumb`. */
  read?(sessionId: string, path: string, full: boolean): Promise<Blob>;
}

/** Any file for a seat, in pieces (COI-4928). Needs `file-upload`. */
export interface FileChannel {
  /** The host's own limit in bytes, from its welcome. */
  maxBytes: number;
  /** Most bytes one seat holds, so no message carries more. Some hosts do not say. */
  budgetBytes?: number;
  /** Puts the file on the seat's host and resolves its path, telling `progress` the bytes
   * held so far. Rejects in words. An aborted `signal` drops the partial file. */
  upload(sessionId: string, source: Source, progress: (sent: number) => void, signal?: AbortSignal): Promise<string>;
}

/** The screen as the client saw it. Display text, never trusted. */
export interface FeedbackContext {
  view: string;
  host: string;
  viewport: { width: number; height: number; ratio: number };
  build: string;
  /** The Android app, not a browser. */
  app: boolean;
  at: string;
}

export interface FeedbackReport {
  text: string;
  context: FeedbackContext;
  images: Blob[];
}

/** A note and screenshots kept as a host record. Needs `feedback` (COI-3345). */
export interface FeedbackChannel {
  /** The host's limit per screenshot in bytes. */
  maxBytes: number;
  /** Uploads each image, then the note. Resolves the record's id. Rejects in words. */
  send(report: FeedbackReport, progress?: (done: number, total: number) => void): Promise<string>;
}

/** Guarded actions waiting on Kai's key (COI-3960). Needs the `approval` feature. */
export interface ApprovalChannel {
  list(): Promise<Approval[]>;
  /** Signs with this device's key and sends it, a deny too. Rejects in words. */
  answer(id: string, approve: boolean): Promise<void>;
}

export interface OperatorLoginChannel {
  list(): Promise<OperatorLogin[]>;
  /** The code the sign-in page showed. Rejects in words. */
  code(id: string, code: string): Promise<void>;
  cancel(id: string): Promise<void>;
}

/** A remote device's passkey. Only a daemon that lists `passkey` has one. */
export interface PasskeyChannel {
  /** Spends the one-time code, makes a passkey, and unlocks. Rejects in words. */
  enroll(code: string): Promise<void>;
  /** Asserts the enrolled passkey and unlocks the connection. Rejects in words. */
  assert(): Promise<void>;
}

/** Web Push. Only a daemon that lists `web-push` has one. */
export interface PushChannel {
  /** The daemon's VAPID public key, base64url, to pass as `applicationServerKey`. */
  key(): Promise<string>;
  /** `PushSubscription.toJSON()` as it is. A remote device needs its passkey first. */
  subscribe(subscription: unknown): Promise<void>;
  unsubscribe(endpoint: string): Promise<void>;
}

/** What one host says of its push legs, from `push_status` (COI-6554). Counts and times,
 * never an endpoint. `broker` is what a notify would do at the broker link now. */
export interface PushStatus {
  /** This daemon holds a VAPID key, so it can send to a browser. */
  webPush: boolean;
  subscriptions: number;
  /** Epoch milliseconds of the newest message a push service took, else null. */
  lastOk: number | null;
  broker: "sent" | "no_link" | "unsupported" | "off" | (string & {});
  questionText: boolean;
}

/** What one test push did on a host, per leg. The broker gives no receipt, so `sent`
 * is handed to the link. `push.state`: settled, disabled, no_subscriptions or pending. */
export interface PushTestResult {
  broker: string;
  push: { state: string; tried: number; accepted: number };
}

/** The app's phone-held key. Needs a daemon with `device-key` and the plugin. */
export interface DeviceKeyChannel {
  /** The phone's own state, answered without a prompt. */
  status(): Promise<KeyStatus>;
  /** Spends the one-time code, makes a Keystore key, and unlocks. Rejects in words. */
  enroll(code: string): Promise<void>;
  /** Asks for a fingerprint, signs the challenge, and unlocks. Rejects in words. */
  assert(): Promise<void>;
}

/** Sets the host's kind. Only a daemon that lists `host-kind` has one. */
export interface MachineKindChannel {
  /** Resolves the kind the host now holds. A locked device gets a `Refusal`. */
  set(kind: MachineKind): Promise<MachineKind>;
}

/** A seat whose holder went without an exit. `name@ref` is what a reopen names. */
export interface DeadSeat {
  name: string;
  ref: string;
  role: string;
  identity: string;
  seat: string;
  /** When the daemon found it dead, in ms. */
  endedAt: number;
}

/** A seat on a linked host. `id` is `name@host`, which `send_message` takes. */
export interface LinkedSeat {
  id: string;
  host: string;
  role: string;
  identity: string;
  state: string;
}

/** What a reply box hears back. A daemon that names the seat says which one has it. */
export interface ReplyReceipt {
  readonly delivered: boolean;
  /** The seat that has it, `name@host` from a linked host. */
  readonly seat?: string;
  /** Held for the seat, which has not read it yet. */
  readonly queued?: boolean;
}

/** A Discord channel the daemon lists. `name` has no `#`. */
export interface DiscordChannel {
  id: string;
  name: string;
  server: string;
  url: string;
}

export interface HostConnection {
  /** A seat's slash commands and MCP servers for `/` completion (COI-3457).
   * Null from a daemon that serves none. */
  seatHints?(session: string): Promise<SeatHints | null>;
  /** Every connected server's channels. None from a daemon with no Discord source. */
  discordChannels?(): Promise<DiscordChannel[]>;
  /** Seats on linked hosts, asked on demand. A daemon with no mesh answers none. */
  linkedSeats?(): Promise<LinkedSeat[]>;
  /** Where a closed app reads this daemon's widgets, and "" through the broker. */
  readonly widgetsUrl?: string;
  readonly canLaunch: boolean;
  readonly machineKind?: MachineKindChannel;
  readonly canReopen?: boolean;
  /** The daemon answers `reload`, COI-3787. */
  readonly canReload?: boolean;
  /** Routed by the broker, so the daemon starts it locked until accounts unlocks it. */
  readonly brokered?: boolean;
  /** Asks accounts for a new unlock token. Only a brokered connection has it. */
  unlockAgain?(): void;
  /** Ends the unlock now. The daemon answers only a remote device (COI-5407). */
  lock?(): void;
  readonly passkey?: PasskeyChannel;
  readonly approvals?: ApprovalChannel;
  readonly operatorLogins?: OperatorLoginChannel;
  readonly push?: PushChannel;
  readonly deviceKey?: DeviceKeyChannel;
  readonly views?: ViewChannel;
  /** Only a daemon with a connector configured has one (COI-4760). */
  readonly links?: LinkChannel;
  /** Only a daemon whose welcome lists `linear-records` has one (COI-5984). */
  readonly linear?: LinearChannel;
  /** Only a daemon that reads web pages for you has one (COI-4809). */
  readonly previews?: PreviewChannel;
  readonly browser?: BrowserChannel;
  readonly terminals?: TerminalChannel;
  readonly images?: ImageChannel;
  /** Absent until the welcome lists `file-upload`. */
  readonly files?: FileChannel;
  /** Only a daemon with `last-reply` has one. */
  readonly lastReplies?: LastReplyChannel;
  /** The seat's transcript, which the Focus, Default and Verbose views read. */
  readonly transcripts?: TranscriptChannel;
  /** Only a welcome listing `seat-files` reads a seat's AGENTS.md and docs (COI-4979). */
  readonly seatFiles?: SeatFileChannel;
  /** Files a seat has shared, which the viewer reads. */
  readonly media?: MediaChannel;
  readonly feedback?: FeedbackChannel;
  /** Only a durable host's welcome lists `page-store`. */
  readonly pageStore?: PageStoreChannel;
  /** Counts a person opening a page, behind `page-views` (COI-5679). */
  readonly pageViews?: PageViewChannel;
  /** The host reads each seat's mode, model and effort (COI-4108). */
  readonly readsHarness?: boolean;
  /** Present when the host keeps seat timers. Rejects in the host's words. */
  readonly cancelTimer?: (timerId: string) => Promise<void>;
  /** Sends the reply box's text, behind `page-reply`. Rejects with PageStoreRefused. */
  readonly pageReply?: (artifactId: string, text: string) => Promise<ReplyReceipt>;
  /** Types a published page reply into its publishing seat, behind `published-reply`. */
  readonly publishedReply?: (page: string, text: string) => Promise<ReplyReceipt>;
  subscribe(listener: (event: HostEvent) => void): () => void;
  /** Dial now, skipping the backoff. Only a connection that redials has it. */
  retry?(): void;
  /** Ends a seat by its name and ref, which a reused name cannot confuse (COI-3403). */
  closeSeat?(session: string, ref: string, force?: boolean): void;
  /** The daemon holds the pins (its `pins` feature), so every client shares them. */
  readonly sharedPins?: boolean;
  /** Flips one seat's pin on the daemon. Answered by a `pins` event. */
  setPin?(session: string, pinned: boolean): void;
  /** Moves this device's local pins to the daemon once. The daemon's own choices win. */
  mergePins?(pins: Pins): void;
  /** The daemon lists `widgets`, so its set is the one on screen. */
  readonly hasWidgets?: boolean;
  /** Deletes a widget on the daemon, for every device. Answered by a `widgets` event. */
  removeWidget?(id: string): void;
  /** Dismisses or restores a page for all this daemon's clients (`page-dismissals`). */
  dismissPage?(pageId: string, dismissed: boolean): void;
  /** Hands this device's own decisions over, the later winning each page. */
  mergeDismissals?(decisions: PageDecision[]): void;
  /** Marks a kept notice seen on the daemon, for every device (COI-6389). */
  markNoticeSeen?(notifyId: string): void;
  /** Puts one note away on the daemon, for every device (COI-5213). */
  dismissNote?(noteId: string): void;
  /** Types a secret into a form, which the daemon stores and never echoes (COI-5710). */
  answerSecret?(askId: string, value: string): void;
  cancelSecret?(askId: string): void;
  /** Types a stashed draft back into its seat's box, unsent (`draft-stash`). */
  restoreDraft?(draftId: string): void;
  discardDraft?(draftId: string): void;
  /** Puts the line about a stash away, keeping the draft. */
  seeDraft?(draftId: string): void;
  /** Resumes a closed seat under a fresh name. Needs the daemon's `reopen` feature. */
  reopenSeat?(session: string, ref: string): void;
  /** The daemon answers `dismiss`, COI-4018. */
  readonly canDismiss?: boolean;
  /** The link is open and may type. Unset on a host with no link to lose. */
  readonly canType?: boolean;
  /** Takes a dead seat off the Dead list. `treectl resume` can still resume it. */
  dismissSeat?(session: string, ref: string): void;
  /** The daemon answers `dismiss_notice`, COI-4107. */
  readonly canDismissNotice?: boolean;
  /** Closes one of a seat's harness warnings. The next sessions push drops it. */
  dismissNotice?(session: string, notice: string): void;
  /** Restarts an idle seat on its own conversation, so it reads its connectors again. */
  reloadSeat?(session: string, ref: string): void;
  /** The daemon answers `auto_resume`, COI-4042. */
  readonly canAutoResume?: boolean;
  /** Switches a seat's resume-by-itself once its usage limit is over. */
  setAutoResume?(session: string, on: boolean): void;
  attach(sessionId: string, rows: number, cols: number): void;
  /** Asks again for a seat's screen when its replay never drew. No new reference. */
  replay(sessionId: string): void;
  detach(sessionId: string): void;
  /** `inputId` lets a host that lists `input_id` drop a resend it already typed. */
  input(sessionId: string, data: string, inputId?: string): void;
  readonly canInputId?: boolean;
  /** The host takes a composer send as one frame (`compose`). It answers `composed`. */
  readonly canCompose?: boolean;
  compose?(sessionId: string, body: string, paths: readonly string[], sendId: string): void;
  /** `rows` and `cols` are this client's box. A `ptySize` daemon answers `size`. */
  resize(sessionId: string, rows: number, cols: number): void;
  /** The daemon sizes the PTY itself and sends `size`, so the terminal follows it. */
  readonly ptySize?: boolean;
  /** A person is looking at a seat, so a `latest` daemon sizes the PTY to this box. */
  focus?(sessionId: string): void;
  launch(role: string, seat: string): void;
  answer(askId: string, picks: number[], text?: string): void;
  cancelAsk(askId: string): void;
  close(): void;
}
