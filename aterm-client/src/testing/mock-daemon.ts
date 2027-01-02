// A stand-in aterm daemon: aterm.daemon.v1 on a websocket. Replays scenes, records input.
// The jsdom bed drives the app against it: the aterm-client skill's app-tests reference.
import { linearReply, type MockLinear } from "./mock-linear.ts";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { createRequire } from "node:module";
import type { WebSocket } from "ws";
import type { Scene } from "./scenes.ts";
import { sceneFor } from "./scenes.ts";

export const FORMAT = "aterm.daemon.v1";
// Paths come from the directory, not a URL, so vitest's jsdom lane reads them too.
const HERE = import.meta.dirname;
// `require` takes the Node build of `ws` even where a test resolves for a browser.
const { WebSocketServer } = createRequire(`${HERE}/mock`)("ws") as typeof import("ws");
const ROSTER = join(HERE, "..", "lib", "fixtures", "roster.json");
/** What the real daemon offers on a loopback page, so the client takes its real paths. */
const FEATURES = ["pty-size", "terminals", "terminal-label", "browser", "open-url", "background", "close-unpushed", "reopen", "reload", "origin", "last-reply", "notify", "harness", "seat-timers", "notices"];

/** A session as the daemon lists it, plus the scene that draws its screen. */
export interface SessionSpec {
  name: string;
  role: string;
  identity: string;
  seat: string;
  ready: boolean;
  bracketed_paste: boolean;
  kai_drafting: boolean;
  pending: number;
  degraded?: string[];
  context?: { tokens: number; window?: number; source: string };
  /** Harness warnings the daemon read off the seat's screen, COI-4107. */
  notices?: { text: string; since: string }[];
  harness?: { mode?: string; model?: string; effort?: string };
  /** A usage-limited seat and its resume-by-itself switch, COI-4042. */
  limit?: { until?: string; over?: boolean };
  auto_resume?: boolean;
  timers?: { id: string; due: string; note: string }[];
  /** The daemon refuses a timer cancel with this text. */
  refuse_timer_cancel?: string;
  last_reply?: string;
  /** What a `last_reply` returns: the whole text, its age, and whether it was cut. */
  last_reply_text?: string;
  last_reply_age_seconds?: number;
  last_reply_truncated?: boolean;
  /** Seconds since the seat last wrote, as the daemon's session view carries it. */
  quiet_seconds?: number;
  /** How long the daemon has seen the present state. */
  state_seconds?: number;
  /** The seat's "what I'm doing" line and how long ago it set it, in seconds. */
  activity?: string;
  activity_age_seconds?: number;
  /** The screen reading, the `ref` a close takes, and background tasks running. */
  state?: "starting" | "busy" | "idle" | "prompt";
  /** The detector's finer reading, COI-3788. */
  tui?: string;
  ref?: string;
  origin?: "window" | "headless";
  /** The daemon refuses an unforced close, as it does for commits on no remote. */
  unpushed?: boolean;
  background?: number;
  /** The daemon refuses a close with this text, as it does for a held draft. */
  refuse_close?: string;
  /** Which scene draws it: a name from scenes.ts. */
  scene: string;
}

interface Live {
  spec: SessionSpec;
  scene: Scene;
  /** The box each attached socket asked for. The daemon sizes the PTY to it. */
  boxes: Map<WebSocket, { rows: number; cols: number }>;
  /** Columns a wider client holds the PTY at, by the daemon's largest-client rule. */
  wideCols?: number;
  /** Rows a raw client caps the PTY at, however many rows another client asks for. */
  capRows?: number;
  /** The box another active client holds the PTY at (COI-4197). */
  held?: { rows: number; cols: number };
  /** Bytes sent to each socket so far, the stream offset when `offsets` is on. */
  sent: Map<WebSocket, number>;
}

export interface Mock {
  /** http origin. The page and its websocket both live here. */
  url: string;
  /** Every `input` the client typed into a seat, decoded, in order. */
  typed(session: string): string[];
  /** The `input_id` of every `input` frame heard, in order, undefined if none. */
  inputIds: (string | undefined)[];
  /** The box the client last asked a seat for: rows and columns, as the PTY is sized. */
  boxOf(session: string): { rows: number; cols: number } | undefined;
  /** Milliseconds since the client last sent a frame. Large once a resize storm ends. */
  idleMs(): number;
  /** Every `answer` and `cancel_ask` the client sent. */
  answers: { ask_id: string; picks?: number[]; text?: string; cancelled?: boolean }[];
  launches: { role: string; seat: string }[];
  /** The `push_*` frames the client sent, in order. */
  pushCalls: { type: string; push?: unknown }[];
  /** Every `close` target the client sent, as `name@ref`. */
  closes: string[];
  /** Every `close` sent with `force`, as `name@ref`, and every `reopen` target. */
  forced: string[];
  reopens: string[];
  /** Every `reload` target, COI-3787. */
  reloads: string[];
  /** Every `auto_resume` switch, COI-4042. */
  autoResumes: { session: string; on: boolean }[];
  /** Every `dismiss_notice`, as session and text, COI-4116. */
  noticeDismissals: { session: string; text: string }[];
  /** Every `approval_answer` the client sent (COI-3960). */
  approvalAnswers: { approval_id: string; approve: boolean; key_id?: string; signature?: string; credential?: unknown }[];
  /** Opens an approval, as a seat asking for a guarded action would. */
  openApproval(spec?: Partial<{ id: string; kind: string; what: string; host: string; asker: string; expiresInMs: number }>): string;
  /** Every `browser_*` frame and `subscribe` the client sent about a page, in order. */
  browserCalls: { type: string; session?: string; take?: boolean; url?: string; channel?: string }[];
  /** The scene a seat runs, to read what a native dialog received. */
  sceneOf(session: string): Scene | undefined;
  /** Size a seat's PTY to at least this many columns, as a wider client does. */
  holdWide(session: string, cols: number): void;
  /** Hold a seat's PTY to exactly this box, as another active client does. */
  holdBox(session: string, box: { rows: number; cols: number } | null): void;
  /** Hold a seat's PTY to at most this many rows, as a raw client's window does. */
  capRows(session: string, rows: number): void;
  /** Replace a seat's scene and redraw it on every client attached. */
  setScene(session: string, scene: Scene): void;
  /** Change a seat's view, such as its detector reading or ref, and push the roster. */
  patchSession(session: string, patch: Partial<SessionSpec>): void;
  /** Give a seat a finished reply: the first line rides the view, the text a request. */
  setLastReply(session: string, reply: { text: string; ageSeconds?: number; truncated?: boolean }): void;
  /** Send one daemon frame to every client, as the daemon would push it. */
  push(frame: Record<string, unknown>): void;
  /** A notify the daemon keeps until a client marks it seen, sent live to whoever is
   * attached. Needs `noticeLog`. */
  keepNotice(notify: Record<string, unknown>): void;
  /** The `notify_id` of every `notice_seen` heard, in order. */
  noticesSeen: string[];
  /** A seat's agent loads a page, which every later `browser_state` for it carries. */
  loadPage(session: string, page: { url: string; title?: string; cloudflareCheck?: boolean }): void;
  /** The seat's agent acts on its page. Refused while a person holds control, as the
   * daemon's proxy does. Returns whether it landed. */
  agentActs(session: string, page: { url: string; title?: string }): boolean;
  /** A seat's page stops answering the daemon's probe, or answers again (COI-3825). */
  setStalled(session: string, stalled: boolean): void;
  /** A seat's page, as `treectl artifact add` registers it, replayed on subscribe. */
  addArtifact(session: string, artifact: Record<string, unknown>): void;
  /** The daemon closes a page, as a seat's remove or its end does. */
  closeArtifact(session: string, id: string): void;
  /** A hosted page's store, key to value, without deletions. Needs `pageStore`. */
  storeOf(page: string): Record<string, unknown>;
  /** A seat writes a key, as write_page_store does, and every views client hears it. */
  seatWrite(page: string, key: string, value: unknown): void;
  /** Every client's unlock lapses, as a brokered one does: it may no longer type. */
  lockAll(): void;
  /** Every client may type again, as after its key unlocks. */
  unlockAll(): void;
  /** A seat ends on its own, as an exited agent does, and leaves the roster list. */
  endSession(session: string): void;
  /** Add a seat to the roster list, as a launch does. */
  addSession(spec: SessionSpec): void;
  /** Open a plain shell beside a seat, as `spawn` or a stage does. Returns its name. */
  addTerminal(label: string, scene?: Scene): string;
  /** Close the websocket from the daemon's side, as a daemon restart does. */
  dropClients(): void;
  /** Open sockets go silent without closing, as a slept phone's link does.
   * Later dials are unaffected. */
  silenceClients(): void;
  /** `refuse` fails a new dial at once, `hang` never answers it, `ok` serves it.
   * Open sockets are left alone. */
  dials(mode: "ok" | "refuse" | "hang"): void;
  /** Refuses the next `count` dials, then `dials` rules: a cold start that fails once. */
  refuseNext(count: number): void;
  /** Dials that reached the daemon, answered or not, since the mock started. */
  dialCount(): number;
  /** Frame types the daemon received, in order, to see that a probe went out. */
  heard: string[];
  /** The seat of every `focus` frame, in order: a person looking at it (COI-4197). */
  focused: string[];
  /** Every proof the client presented in a `resume` frame, in order. */
  resumes: string[];
  /** Each `compose` frame new to the daemon, in order. A repeated send id is no entry. */
  composes: { session: string; body: string; sendId: string; paths: string[] }[];
  /** Every `compose` frame heard, repeats included, by send id. */
  composeFrames: string[];
  /** The daemon types a `compose` but sends no receipt, as when the link dies after. */
  withholdReceipts(on: boolean): void;
  /** The state the next receipts carry. `held` and `failed` type nothing. */
  receiptState(state: "queued" | "held" | "failed", reason?: string): void;
  /** Every `enroll_code` a `device_enroll_begin` carried. The live code is `abcd2345`. */
  enrollCodes: string[];
  /** Each file taken whole over `file_upload`, and each partial one aborted. */
  fileUploads: { session: string; name: string; bytes: Buffer }[];
  fileAborts: string[];
  /** Each `image_upload` taken: the seat, and the bytes sent. */
  uploads: { session: string; bytes: Buffer }[];
  /** The daemon refuses every `image_upload` with this reason, until set back to null. */
  refuseUploads(reason: string | null): void;
  /** Each `image_thumb` asked: the seat, the path, and whether it wanted it whole. */
  thumbReads: { session: string; path: string; full: boolean }[];
  /** Puts bytes at an upload path, as if another device had sent them. */
  hostImage(path: string, bytes: Buffer): void;
  /** Each `feedback` taken: the note, the screen it names, and the screenshots' bytes. */
  feedbacks: { text: string; screen: Record<string, unknown>; images: Buffer[] }[];
  /** Every `feedback_image` and `feedback` frame heard, to count what a retry resent. */
  feedbackFrames: string[];
  /** The daemon refuses the next `feedback` frame with this reason, then serves again. */
  refuseFeedbackOnce(reason: string): void;
  /** Staged screenshot tokens stop holding, as ten minutes or a redial does. */
  expireFeedbackImages(): void;
  /** What a seat's transcript holds. The mock answers `transcript` from it. */
  setTranscript(session: string, items: unknown[]): void;
  /** Items written to a seat's transcript after the client's last read. */
  appendTranscript(session: string, items: unknown[]): void;
  /** The daemon refuses a seat's `transcript` with this reason, until set to null. */
  refuseTranscript(session: string, reason: string | null): void;
  /** Delays this seat's `transcript` answer by this many ms, 0 to stop. */
  holdTranscript(session: string, ms: number): void;
  /** The pins the daemon holds, with its `pins` option. */
  pinsNow(): { pinned: string[]; unpinned: string[] };
  /** The dismissed pages the daemon holds, with its `dismissals` option (COI-4804). */
  dismissalsNow(): MockDismissal[];
  /** A seat leaves a note, with the `notes` option (COI-5213). */
  addNote(note: { text: string; session?: string; role?: string; identity?: string; at?: string }): string;
  /** The ids of the notes the daemon holds now, newest first. */
  notesNow(): string[];
  /** A seat asks for a secret, with the `secrets` option. Returns the ask id. */
  askSecret(ask: { path: string; from?: string; note?: string }): string;
  /** What answered forms stored, by path. The value never goes back out. */
  secretsStored(): Record<string, string>;
  /** Another device's decision, or a restore, which every client hears. */
  decidePage(pageId: string, dismissed: boolean): void;
  /** Drop every held decision, as a daemon that has not heard this device's. */
  forgetDismissals(): void;
  /** Every `attach` the client sent, with the offset it named, in order. */
  attachCalls: { session: string; replay: boolean; offset?: number }[];
  publishedReplies: { page: string; body: string }[];
  /** Replies this mock refused with no_publisher. */
  publishedMisses: string[];
  /** The checkouts `seat_files` lists for a seat, each file with its text. */
  setSeatFiles(session: string, repos: MockRepo[]): void;
  /** The daemon refuses a seat's file frames with this reason, until set to null. */
  refuseSeatFiles(reason: string | null): void;
  /** Every `seat_file` the client sent, as `<repo>/<path>`, in order. */
  seatFileReads: string[];
  /** Every `transcript` request the client sent, in order. */
  transcriptCalls: { session: string; since?: string; before?: string; limit?: number }[];
  /** The address of each `link_preview`, in order. */
  previewCalls: string[];
  /** The page ids a client asked whether this daemon keeps (COI-5509). */
  pageFinds: string[];
  /** The refs of each `link_resolve`, in order. */
  linkCalls: string[][];
  /** Every `linear_*` frame the client sent, in order. */
  linearCalls: Record<string, unknown>[];
  /** Every `transcript_search` the client sent, in order. */
  searchCalls: { session: string; query: string }[];
  /** A seat shares a file. The mock keeps its bytes and pushes the descriptor. */
  shareMedia(session: string, file: { name: string; mime: string; kind: "image" | "video" | "file"; bytes: Buffer; unreadable?: boolean }, options?: { focus?: boolean }): string;
  /** The host drops a shared file, as it does when a seat's shelf is full. */
  closeMedia(session: string, id: string): void;
  /** Every `media_read` the client sent: the file and where in it. */
  mediaReads: { media: string; offset: number; length: number }[];
  /** The resume window passes: every proof the daemon issued stops holding. */
  endResumeWindow(): void;
  stop(): Promise<void>;
}

function encode(text: string): string {
  return Buffer.from(text, "utf8").toString("base64");
}

/** A full redraw: clear, home, rows joined. A harness does this on resize. */
export function paint(lines: string[]): string {
  return `\x1b[2J\x1b[H${lines.join("\r\n")}`;
}

export function loadSessions(): SessionSpec[] {
  return JSON.parse(readFileSync(`${HERE}/fixtures/sessions.json`, "utf8")) as SessionSpec[];
}

/** A host with a Linear sign-in (COI-5984): its records, and whether it may write. */
export type { MockLinear } from "./mock-linear.ts";

/** A configured connector: its patterns and an answer per ref. */
export type MockLinks = { patterns: { source: string; pattern: string }[]; answers?: Record<string, object> };

/** What the mock answers per address. One it lacks is `none`. */
export type MockPreviews = Record<string, object>;

/** `lock`: read only until a key unlocks (COI-3305). `images`: Add image. `webPush`:
 * Notify when closed. */
type MockDismissal = { page_id: string; at: string; dismissed: boolean };
export interface MockRepo {
  repo: string;
  branch?: string;
  files: Record<string, string>;
}

/** What a test bed host says of its push legs. `test` is what push_test answers. */
export type MockPushStatus = { webPush?: boolean; subscriptions?: number; lastOk?: string; broker?: string; questionText?: boolean; test?: { broker: string; state: string; tried?: number; accepted?: number }; refuseTest?: string };

export type MockOptions = { pageFindRefusal?: string; noticeLog?: boolean; passkey?: boolean; autoResume?: boolean; dismissals?: boolean; notes?: boolean; secrets?: boolean; sessions?: SessionSpec[]; port?: number; lock?: boolean; images?: boolean; files?: number; fileBudget?: number; thumbs?: boolean; feedback?: boolean; version?: string; transcript?: boolean; seatFiles?: boolean; transcriptSearch?: boolean; transcriptSearchAll?: boolean; media?: boolean; artifacts?: boolean; pageStore?: boolean; publishedReply?: boolean; noPublisher?: boolean; offsets?: boolean; webPush?: boolean; pushStatus?: MockPushStatus; launchDelayMs?: number; pinnedRoles?: string[]; pins?: boolean; deadSeats?: number; approvals?: boolean; noBrowser?: boolean; browserClose?: boolean; compose?: boolean; inputId?: boolean; links?: MockLinks; linear?: MockLinear; linked?: { name: string; host: string; role: string; identity: string; seat: string; state?: string }[]; daemonId?: string; node?: string; contained?: boolean; previews?: MockPreviews; channels?: { id: string; name: string; server: string; url: string }[]; hints?: { commands: { name: string; arg?: "mcp-server"; summary?: string }[]; servers: string[] } };
export async function startMock(options: MockOptions = {}): Promise<Mock> {
  const roster = JSON.parse(readFileSync(ROSTER, "utf8")) as { roles: { slug: string; pinned_by_default?: boolean }[] };
  // Roles the roster marks pinned by default, as a daemon with the attribute would.
  for (const role of roster.roles) if (options.pinnedRoles?.includes(role.slug)) role.pinned_by_default = true;
  // A daemon with no browser to stream does not list the feature.
  const base = () => (options.noBrowser ? FEATURES.filter((feature) => feature !== "browser") : options.browserClose ? [...FEATURES, "browser-close"] : FEATURES);
  const served = () => (options.noticeLog ? [...base(), "notify_replay", "notify_log"] : base());
  // A daemon with the notice log keeps each notify until a client marks it seen.
  const noticeLog: { frame: Record<string, unknown>; id: string; seen: boolean }[] = [];
  const unseenNotices = () => noticeLog.filter((each) => !each.seen).map((each) => each.frame);
  const live = new Map<string, Live>();
  const typedBy = new Map<string, string[]>();
  const inputIdsHeard: (string | undefined)[] = [];
  const inputIdsTyped = new Set<string>();
  let uploadRefusal: string | null = null;
  const held = new Map<string, Buffer>();
  // Pending approvals by id, as the daemon lists them.
  const approvals = new Map<string, { id: string; kind: string; what: string; host: string; asker: string; expires: string }>();
  let feedbackRefusal: string | null = null;
  const staged = new Map<string, Buffer>();
  let stagedCount = 0;
  const clients = new Set<WebSocket>();
  // Sockets that went silent: they stay open but speak and hear nothing.
  const silent = new WeakSet<WebSocket>();
  let dialMode: "ok" | "refuse" | "hang" = "ok";
  let dials = 0;
  let refusals = 0;
  const heard: string[] = [];
  // Sends by id, so a repeat is told from a new one the way the daemon does.
  const composed = new Map<string, { body: string; state: string }>();
  const composes: Mock["composes"] = [];
  const partial = new Map<string, { name: string; size: number; pieces: Buffer[]; held: number }>();
  const composeFrames: string[] = [];
  let withholding = false;
  let receipt: "queued" | "held" | "failed" = "queued";
  let receiptReason: string | undefined;
  const focused: string[] = [];
  let lastFrameAt = Date.now();
  const lastBox = new Map<string, { rows: number; cols: number }>();
  const closed = new Map<string, SessionSpec>();
  const artifactFrames = new Map<string, Record<string, unknown>>();
  // A durable host's page stores, and which sockets have unlocked.
  type StoreEntry = { key: string; value: unknown; rev: number; updated_at: string; by: "person" | "seat" };
  const stores = new Map<string, { rev: number; entries: Map<string, StoreEntry> }>();
  const unlocked = new Set<unknown>();
  const storeFor = (page: string) => stores.get(page) ?? stores.set(page, { rev: 0, entries: new Map() }).get(page)!;
  const storePut = (page: string, key: string, value: unknown, by: StoreEntry["by"]): StoreEntry => {
    const store = storeFor(page);
    const entry = { key, value: value ?? null, rev: ++store.rev, updated_at: new Date().toISOString(), by };
    store.entries.set(key, entry);
    broadcast({ type: "page_store_changed", artifact_id: page, rev: store.rev, entries: [entry] });
    return entry;
  };
  const storeFeatures = () => [...(options.artifacts ? ["artifacts"] : []), ...(options.pageStore ? ["page-store", "page-reply"] : []), ...(options.publishedReply ? ["published-reply"] : [])];
  const mock = { autoResumes: [] as { session: string; on: boolean }[], answers: [] as Mock["answers"], launches: [] as Mock["launches"], closes: [] as string[], forced: [] as string[], reopens: [] as string[], reloads: [] as string[], noticeDismissals: [] as Mock["noticeDismissals"], approvalAnswers: [] as Mock["approvalAnswers"], browserCalls: [] as Mock["browserCalls"], pushCalls: [] as Mock["pushCalls"], resumes: [] as string[], enrollCodes: [] as string[], uploads: [] as Mock["uploads"], fileUploads: [] as Mock["fileUploads"], fileAborts: [] as string[], thumbReads: [] as Mock["thumbReads"], feedbacks: [] as Mock["feedbacks"], feedbackFrames: [] as string[], mediaReads: [] as Mock["mediaReads"], transcriptCalls: [] as Mock["transcriptCalls"], previewCalls: [] as string[], pageFinds: [] as string[], linkCalls: [] as Mock["linkCalls"], linearCalls: [] as Mock["linearCalls"], searchCalls: [] as Mock["searchCalls"], attachCalls: [] as Mock["attachCalls"], publishedReplies: [] as { page: string; body: string }[], publishedMisses: [] as string[], noticesSeen: [] as string[] };
  const shared = new Map<string, { session: string; name: string; mime: string; kind: string; bytes: Buffer; at: number; unreadable?: boolean }>();
  const mediaFrame = (id: string) => {
    const file = shared.get(id)!;
    return { type: "media", session: file.session, media: { id, name: file.name, mime: file.mime, kind: file.kind, size: file.bytes.length, at: new Date(file.at).toISOString() } };
  };
  const transcripts = new Map<string, unknown[]>();
  const seatRepos = new Map<string, MockRepo[]>();
  const seatFileReads: string[] = [];
  let seatFileRefusal: string | null = null;
  const transcriptRefusals = new Map<string, string>();
  const transcriptHolds = new Map<string, number>();
  // A seat's browser: the agent drives until a screen takes control.
  // `client` is the name each connection was given.
  const pages = new Map<string, { holder: WebSocket | null; url: string; title?: string; cloudflareCheck?: boolean; stalled?: boolean }>();
  // Seats whose page a screen closed: no page until the seat loads one.
  const closedPages = new Set<string>();
  const names = new WeakMap<WebSocket, string>();
  const browserState = (session: string, socket: WebSocket, id?: unknown): Record<string, unknown> => {
    if (closedPages.has(session)) return { type: "browser_state", id, session, state: "none", client: names.get(socket) };
    const page = pages.get(session) ?? { holder: null, url: "about:blank" };
    return { type: "browser_state", id, session, state: "live", driver: page.holder ? "person" : "agent", ...(page.holder ? { holder: names.get(page.holder) } : {}), url: page.url, title: page.title ?? "", ...(page.cloudflareCheck ? { cloudflare_check: true } : {}), ...(page.stalled ? { stalled: true } : {}), client: names.get(socket) };
  };
  const tellWatchers = (session: string): void => {
    for (const socket of clients) send(socket, browserState(session, socket));
  };
  // Proofs the locked daemon honours. One use each, as the contract says.
  const proofs = new Set<string>();
  let proofCount = 0;
  const mintProof = (): string => {
    const proof = `proof-${++proofCount}`;
    proofs.add(proof);
    return proof;
  };
  const unlockedFeatures = ["device-key", "resume"];
  const pushFeature = [...(options.webPush ? ["web-push"] : []), ...(options.pushStatus ? ["push-status"] : [])];

  const add = (spec: SessionSpec): void => {
    live.set(spec.name, { spec, scene: sceneFor(spec.scene, spec), boxes: new Map(), sent: new Map() });
  };
  for (const spec of options.sessions ?? loadSessions()) add(spec);

  const send = (socket: WebSocket, frame: Record<string, unknown>): void => {
    if (socket.readyState === socket.OPEN && !silent.has(socket)) socket.send(JSON.stringify(frame));
  };
  // The daemon replays a browser's newest frame to a screen that starts watching.
  const lastFrames = new Map<string, Record<string, unknown>>();
  // The daemon's one set of dismissed pages, the later decision winning.
  const dismissalSet = new Map<string, MockDismissal>();
  const dismissalsFrame = (id?: unknown) => ({ type: "page_dismissals", ...(id ? { id } : {}), dismissals: [...dismissalSet.values()] });
  const dismissalFeature = () => [...(options.dismissals ? ["page-dismissals"] : []), ...(options.notes ? ["notes"] : [])];
  // Oldest first, as the daemon keeps them, and sent newest first.
  const noteRows: { id: string; session: string; role: string; identity: string; text: string; at: string }[] = [];
  const notesFrame = (id?: unknown) => ({ type: "notes", ...(id ? { id } : {}), notes: [...noteRows].reverse() });
  // Forms a seat asked, and what answered ones stored (COI-5710).
  const secretRows = new Map<string, Record<string, unknown>>();
  const stored: Record<string, string> = {};
  // The daemon's one set of pins, shared by every client.
  const pinSet = { pinned: [] as string[], unpinned: [] as string[] };
  const pinsFrame = (id?: unknown) => ({ type: "pins", ...(id ? { id } : {}), pins: { pinned: [...pinSet.pinned], unpinned: [...pinSet.unpinned] } });
  const broadcast = (frame: Record<string, unknown>): void => {
    if (frame.type === "browser_frame") lastFrames.set(String(frame.session), frame);
    for (const socket of clients) send(socket, frame);
  };
  // Plain shells by name, each with its seat. Attached like a seat, listed apart.
  const shells = new Map<string, string>();
  const sessionsFrame = (): Record<string, unknown> => ({
    type: "sessions",
    sessions: [...live.values()].filter(({ spec }) => !shells.has(spec.name)).map(({ spec }) => withoutScene(spec)),
    terminals: [...shells].map(([name, label]) => ({ name, label })),
    // Seats whose holder died, as the daemon lists them, newest first.
    ...(options.deadSeats ? { dead: Array.from({ length: options.deadSeats }, (_, at) => ({ name: `eng-platform-dead-${at + 1}`, ref: `d${String(at + 1).padStart(7, "0")}`, role: "eng-platform", identity: `Dead-${at + 1}`, seat: "claude", started: new Date(Date.now() - (at + 2) * 3600_000).toISOString(), ended: new Date(Date.now() - (at + 1) * 3600_000).toISOString() })) } : {}),
  });
  const addShell = (label: string, scene?: Scene): string => {
    const name = `terminal-${shells.size + 1}`;
    shells.set(name, label);
    add({ name, role: "terminal", identity: "shell", seat: "zsh", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "shell" });
    if (scene) live.get(name)!.scene = scene;
    return name;
  };

  /** Draw a seat at the size its client asked for. A client of this one's size only. */
  const draw = (seat: Live, socket: WebSocket, attach = false): void => {
    const own = seat.boxes.get(socket);
    if (!own) return;
    const box = seat.held ?? { rows: Math.min(own.rows, seat.capRows ?? own.rows), cols: Math.max(own.cols, seat.wideCols ?? 0) };
    send(socket, { type: "size", session: seat.spec.name, rows: box.rows, cols: box.cols });
    const text = attach && seat.scene.history ? seat.scene.history(box.cols, box.rows) : paint(seat.scene.render(box.cols, box.rows));
    const data = encode(text);
    // With `offsets` the stream is counted as the daemon counts it.
    const at = seat.sent.get(socket) ?? 0;
    seat.sent.set(socket, at + Buffer.from(data, "base64").length);
    send(socket, { type: "output", session: seat.spec.name, data, ...(options.offsets ? { offset: at } : {}) });
  };
  const redraw = (seat: Live): void => {
    for (const socket of seat.boxes.keys()) draw(seat, socket);
  };

  const hung = new Set<import("node:stream").Duplex>();
  const wss = new WebSocketServer({ noServer: true });
  wss.on("connection", (socket) => {
    clients.add(socket);
    names.set(socket, `screen-${clients.size}`);
    socket.on("close", () => {
      clients.delete(socket);
      unlocked.delete(socket);
      for (const seat of live.values()) seat.boxes.delete(socket);
    });
    socket.on("message", (raw) => {
      if (silent.has(socket)) return;
      lastFrameAt = Date.now();
      const frame = JSON.parse(String(raw)) as Record<string, unknown> & { type: string; id?: string; session?: string };
      heard.push(frame.type);
      const seat = frame.session ? live.get(frame.session) : undefined;
      switch (frame.type) {
        case "hello":
          if (options.lock) {
            send(socket, { type: "welcome", format: FORMAT, version: options.version ?? "testbed", features: [...served(), ...unlockedFeatures, ...(options.passkey ? ["passkey"] : []), ...(options.transcript ? ["transcript"] : []), ...(options.seatFiles ? ["seat-files"] : []), ...(options.compose ? ["compose"] : []), ...(options.autoResume ? ["auto-resume"] : []), ...(options.autoResume ? ["auto-resume"] : []), ...(options.inputId ? ["input_id"] : []), ...dismissalFeature(), ...storeFeatures(), ...pushFeature], typing: { allowed: false, reason: "passkey_required", device_key: "enrolled" } });
          } else {
            send(socket, { type: "welcome", format: FORMAT, version: options.version ?? "testbed", ...(options.daemonId ? { daemon_id: options.daemonId } : {}), ...(options.node ? { node: options.node, ...(options.contained ? { contained: true } : {}) } : {}), features: [...served(), ...(options.channels ? ["discord-channels"] : []), ...(options.hints ? ["seat-hints"] : []), ...(options.previews ? ["link-preview"] : []), ...(options.images ? ["image-upload"] : []), ...(options.files ? ["file-upload"] : []), ...(options.images && options.thumbs ? ["image-thumb"] : []), ...(options.feedback ? ["feedback"] : []), ...(options.compose ? ["compose"] : []), ...(options.autoResume ? ["auto-resume"] : []), ...(options.inputId ? ["input_id"] : []), ...(options.transcript ? ["transcript"] : []), ...(options.seatFiles ? ["seat-files"] : []), ...(options.transcriptSearch ? ["transcript_search"] : []), ...(options.transcriptSearchAll ? ["transcript_search_all"] : []), ...(options.media ? ["media"] : []), ...(options.pins ? ["pins"] : []), ...(options.approvals ? ["approval", "device-key"] : []), ...(options.links ? ["link-resolve"] : []), ...(options.linear ? ["linear-records", ...(options.linear.write ? ["linear-write"] : [])] : []), ...dismissalFeature(), ...storeFeatures(), ...pushFeature], typing: { allowed: true }, ...(options.files ? { file_max_bytes: options.files } : {}), ...(options.fileBudget ? { file_budget_bytes: options.fileBudget } : {}), ...(options.links ? { link_patterns: options.links.patterns } : {}) });
            unlocked.add(socket);
          }
          return;
        case "page_store_get": {
          const page = String(frame.artifact_id);
          if (!artifactFrames.has(page)) return void send(socket, { type: "error", id: frame.id, artifact_id: page, error: "no such page", reason: "no_artifact" });
          const store = storeFor(page);
          const since = typeof frame.since_rev === "number" ? frame.since_rev : null;
          const entries = [...store.entries.values()].filter((entry) => (since === null ? entry.value !== null : entry.rev > since));
          send(socket, { type: "page_store", id: frame.id, artifact_id: page, rev: store.rev, entries, ...(since === null ? { full: true } : {}) });
          return;
        }
        case "page_store_put": {
          const page = String(frame.artifact_id);
          if (!unlocked.has(socket)) return void send(socket, { type: "error", id: frame.id, artifact_id: page, error: "unlock this device before it answers a page", reason: "locked" });
          if (!artifactFrames.has(page)) return void send(socket, { type: "error", id: frame.id, artifact_id: page, error: "no such page", reason: "no_artifact" });
          const entry = storePut(page, String(frame.key), frame.value, "person");
          send(socket, { type: "page_stored", id: frame.id, artifact_id: page, rev: entry.rev });
          return;
        }
        case "timer_cancel": {
          const seat = [...live.values()].find(({ spec }) => spec.timers?.some((timer) => timer.id === frame.target));
          if (!seat) return void send(socket, { type: "error", id: frame.id, code: 2, error: `no timer "${String(frame.target)}" is pending` });
          if (seat.spec.refuse_timer_cancel) return void send(socket, { type: "error", id: frame.id, code: 2, error: seat.spec.refuse_timer_cancel });
          seat.spec.timers = seat.spec.timers!.filter((timer) => timer.id !== frame.target);
          broadcast(sessionsFrame());
          return void send(socket, { type: "timer_cancelled", id: frame.id, text: `${String(frame.target)} cancelled` });
        }
        case "page_reply": {
          const page = String(frame.artifact_id);
          if (options.publishedReply && options.noPublisher) {
            mock.publishedMisses.push(page);
            return void send(socket, { type: "error", id: frame.id, artifact_id: page, error: "no machine that answered published this page", reason: "no_publisher" });
          }
          if (options.publishedReply && !artifactFrames.has(page)) {
            // A page another daemon published: the daemon relays it to that seat.
            mock.publishedReplies.push({ page, body: String(frame.body) });
            return void send(socket, { type: "page_replied", id: frame.id, artifact_id: page, delivered: 1, session: "keen-beetle@ser8" });
          }
          if (!unlocked.has(socket)) return void send(socket, { type: "error", id: frame.id, artifact_id: page, error: "unlock this device before it replies to a page", reason: "locked" });
          if (!artifactFrames.has(page)) return void send(socket, { type: "error", id: frame.id, artifact_id: page, error: "no such page", reason: "no_artifact" });
          const entry = storePut(page, `treehouse.reply.${storeFor(page).rev + 1}`, String(frame.body), "person");
          send(socket, { type: "page_replied", id: frame.id, artifact_id: page, rev: entry.rev, delivered: 1 });
          return;
        }
        case "device_enroll_begin": {
          // As aterm/passkey.go's spendCode: case and the dash do not count.
          const given = String(frame.enroll_code);
          mock.enrollCodes.push(given);
          if (given.toLowerCase().replace(/[-\s]/g, "") !== "abcd2345") return void send(socket, { type: "error", id: frame.id, code: 2, error: "that is not the enrollment code" });
          send(socket, { type: "device_enroll_challenge", id: frame.id, challenge: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" });
          return;
        }
        case "device_enroll_finish":
          send(socket, { type: "device_enrolled", id: frame.id, key_id: "k1" });
          return;
        case "device_assert_begin":
          send(socket, { type: "device_assert_challenge", id: frame.id, challenge: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" });
          return;
        case "device_assert_finish":
          send(socket, { type: "device_asserted", id: frame.id, resume: mintProof(), expires_in: 600 });
          send(socket, { type: "typing", typing: { allowed: true } });
          unlocked.add(socket);
          return;
        case "resume": {
          const presented = String(frame.resume);
          mock.resumes.push(presented);
          if (!proofs.delete(presented)) {
            send(socket, { type: "error", id: frame.id, code: 6, error: "the unlock ended", reason: "resume_ended" });
            return;
          }
          send(socket, { type: "resumed", id: frame.id, resume: mintProof(), expires_in: 600 });
          send(socket, { type: "typing", typing: { allowed: true } });
          unlocked.add(socket);
          return;
        }
        case "subscribe":
          if (frame.channel === "sessions") send(socket, sessionsFrame());
          if (frame.channel === "sessions" && options.pins) send(socket, pinsFrame());
          if (frame.channel === "sessions" && options.dismissals) send(socket, dismissalsFrame());
          if (frame.channel === "sessions" && options.notes) send(socket, notesFrame());
          if (frame.channel === "sessions" && options.noticeLog) for (const note of unseenNotices()) send(socket, { type: "notify", notify: note, replay: true });
          if (frame.channel === "sessions" && options.secrets) for (const row of secretRows.values()) send(socket, { type: "secret_ask", secret_ask: row });
          if (frame.channel === "media") for (const id of shared.keys()) send(socket, mediaFrame(id));
          if (frame.channel === "views") for (const page of artifactFrames.values()) send(socket, page);
          if (frame.channel === "open_url") {
            mock.browserCalls.push({ type: "subscribe", channel: "open_url" });
            send(socket, { type: "subscribed", id: frame.id, channel: "open_url" });
          }
          return;
        case "browser_watch":
          mock.browserCalls.push({ type: "browser_watch", session: String(frame.session) });
          if (!pages.has(String(frame.session))) pages.set(String(frame.session), { holder: null, url: "about:blank" });
          send(socket, browserState(String(frame.session), socket, frame.id));
          const replay = lastFrames.get(String(frame.session));
          if (replay) send(socket, replay);
          return;
        case "push_status":
        case "push_test": {
          const model = options.pushStatus;
          if (!model) return void send(socket, { type: "error", id: frame.id, error: `the test bed daemon does not model ${frame.type}` });
          mock.pushCalls.push({ type: frame.type });
          if (frame.type === "push_status") {
            return void send(socket, { type: "push_status", id: frame.id, push_status: { web_push: model.webPush ?? false, subscriptions: model.subscriptions ?? 0, ...(model.lastOk ? { last_ok: model.lastOk } : {}), broker: model.broker ?? "off", question_text: model.questionText ?? false } });
          }
          if (model.refuseTest) return void send(socket, { type: "error", id: frame.id, error: model.refuseTest, reason: "passkey_required" });
          const test = model.test ?? { broker: "off", state: "disabled" };
          return void send(socket, { type: "push_tested", id: frame.id, broker: test.broker, push_leg: { state: test.state, tried: test.tried ?? 0, accepted: test.accepted ?? 0 } });
        }
        case "push_key":
        case "push_subscribe":
        case "push_unsubscribe": {
          if (!options.webPush) return void send(socket, { type: "error", id: frame.id, error: `the test bed daemon does not model ${frame.type}` });
          mock.pushCalls.push({ type: frame.type, push: frame.push });
          const reply = { push_key: "push_key", push_subscribe: "push_subscribed", push_unsubscribe: "push_unsubscribed" }[frame.type];
          // A 65 byte uncompressed P-256 point, base64url, as the daemon's public key is.
          send(socket, { type: reply, id: frame.id, ...(frame.type === "push_key" ? { key: Buffer.alloc(65, 4).toString("base64url") } : {}) });
          return;
        }
        case "browser_unwatch": {
          const session = String(frame.session);
          mock.browserCalls.push({ type: "browser_unwatch", session });
          // As the daemon does: a holder that leaves hands control back.
          const page = pages.get(session);
          if (page?.holder === socket) {
            page.holder = null;
            tellWatchers(session);
          }
          return;
        }
        case "browser_control": {
          const session = String(frame.session);
          mock.browserCalls.push({ type: "browser_control", session, take: frame.take === true });
          const page = pages.get(session);
          if (page) page.holder = frame.take === true ? socket : null;
          tellWatchers(session);
          return;
        }
        case "browser_close": {
          const session = String(frame.session);
          mock.browserCalls.push({ type: "browser_close", session });
          if (!options.browserClose) return void send(socket, { type: "error", id: frame.id, error: "the test bed daemon does not model browser_close" });
          pages.delete(session);
          closedPages.add(session);
          tellWatchers(session);
          return;
        }
        case "browser_navigate": {
          const session = String(frame.session);
          mock.browserCalls.push({ type: "browser_navigate", session, url: String(frame.url) });
          const page = pages.get(session);
          // The daemon refuses a drive from a screen that does not hold control.
          if (page?.holder === socket) {
            Object.assign(page, { url: String(frame.url), title: undefined, cloudflareCheck: undefined });
            tellWatchers(session);
          }
          return;
        }
        case "list":
          // `mesh` adds the linked hosts' seats, apart, as the daemon does.
          send(socket, { ...sessionsFrame(), ...(frame.mesh ? { remote: (options.linked ?? []).map((seat) => ({ ...seat, to: `${seat.name}@${seat.host}` })) } : {}), id: frame.id });
          return;
        case "page_find":
          mock.pageFinds.push(String(frame.page_id));
          if (options.pageFindRefusal) return void send(socket, { type: "error", id: frame.id, error: "unlock with a passkey", reason: options.pageFindRefusal });
          return void send(socket, { type: "page_found", id: frame.id, page_id: frame.page_id, held: artifactFrames.has(String(frame.page_id)) });
        case "link_preview":
          mock.previewCalls.push(String(frame.url));
          send(socket, { type: "link_preview", id: frame.id, preview: { url: frame.url, state: "none", ...options.previews?.[String(frame.url)] } });
          return;
        case "discord_channels":
          send(socket, { type: "discord_channels", id: frame.id, channels: options.channels ?? [] });
          return;
        case "seat_hints":
          send(socket, { type: "seat_hints", id: frame.id, hints: options.hints ?? null });
          return;
        case "last_reply": {
          const spec = live.get(String(frame.target))?.spec;
          const reply = spec?.last_reply_text === undefined ? { session: String(frame.target), text: "" } : { session: spec.name, text: spec.last_reply_text, truncated: spec.last_reply_truncated === true, at: new Date(Date.now() - (spec.last_reply_age_seconds ?? 0) * 1000).toISOString() };
          send(socket, { type: "last_reply", id: frame.id, session: reply.session, reply });
          return;
        }
        case "link_resolve": {
          const refs = frame.refs as string[];
          mock.linkCalls.push(refs);
          if (!unlocked.has(socket)) send(socket, { type: "error", id: frame.id, reason: "passkey_required", error: "unlock this device first" });
          else send(socket, { type: "link_resolve", id: frame.id, links: refs.map((ref) => ({ ref, source: "tracker", state: "unavailable", ...options.links?.answers?.[ref] })) });
          return;
        }
        case "linear_list":
        case "linear_record":
        case "linear_comment":
        case "linear_status": {
          mock.linearCalls.push(frame);
          if (!options.linear) return;
          if (!unlocked.has(socket)) return void send(socket, { type: "error", id: frame.id, reason: "passkey_required", error: "unlock this device first" });
          const answer = linearReply(options.linear, frame);
          send(socket, "reply" in answer ? answer.reply : { type: "error", id: frame.id, reason: answer.refusal.reason, error: answer.refusal.error });
          return;
        }
        case "seat_files":
        case "seat_file": {
          const session = String(frame.session);
          if (seatFileRefusal) {
            send(socket, { type: "error", id: frame.id, session, reason: seatFileRefusal, error: `no file: ${seatFileRefusal}` });
            return;
          }
          const repos = seatRepos.get(session) ?? [];
          const at = "2026-12-14T22:00:00Z";
          if (frame.type === "seat_files") {
            const listed = repos.map(({ repo, branch, files }) => ({ repo, branch, files: Object.entries(files).map(([path, text]) => ({ path, size: text.length, updated_at: at })) }));
            send(socket, { type: "seat_files", id: frame.id, session, ...(listed.length ? { repos: listed } : {}) });
            return;
          }
          const found = repos.find((each) => each.repo === frame.repo);
          const text = found?.files[String(frame.path)];
          seatFileReads.push(`${frame.repo}/${frame.path}`);
          if (!found || text === undefined) send(socket, { type: "error", id: frame.id, session, reason: "no_file", error: "no readable file" });
          else send(socket, { type: "seat_file", id: frame.id, session, repo: found.repo, branch: found.branch, path: frame.path, text, size: text.length, updated_at: at });
          return;
        }
        case "transcript": {
          const session = String(frame.session);
          const since = typeof frame.since === "string" ? frame.since : undefined;
          const before = typeof frame.before === "string" ? frame.before : undefined;
          const limit = typeof frame.limit === "number" ? frame.limit : undefined;
          mock.transcriptCalls.push({ session, ...(since ? { since } : {}), ...(before ? { before } : {}), ...(limit ? { limit } : {}) });
          const reason = transcriptRefusals.get(session);
          if (reason) {
            send(socket, { type: "error", id: frame.id, session, reason, error: `no transcript: ${reason}` });
            return;
          }
          const all = transcripts.get(session) ?? [];
          // A cursor is an index here. The client never reads one.
          const size = limit ?? 50;
          const to = before === undefined ? all.length : Number(before);
          const from = since !== undefined ? Number(since) : Math.max(0, to - size);
          if (!Number.isInteger(from) || !Number.isInteger(to)) {
            send(socket, { type: "error", id: frame.id, session, reason: "bad_cursor", error: "bad cursor" });
            return;
          }
          const answer = { type: "transcript", id: frame.id, session, reader: "claude", items: all.slice(from, to), cursor: String(all.length), ...(from > 0 ? { older: String(from) } : {}), more: from > 0, updated_at: new Date().toISOString() };
          const hold = transcriptHolds.get(session) ?? 0;
          if (hold > 0) setTimeout(() => send(socket, answer), hold);
          else send(socket, answer);
          return;
        }
        case "transcript_search": {
          // The daemon's rule: text, tool line, output, case folded, no peers.
          const query = String(frame.query ?? "").trim();
          const needle = query.toLowerCase();
          const search = (session: string) => {
            const all = (transcripts.get(session) ?? []) as { id: string; kind: string; text?: string; for?: string; shared?: boolean; at?: string; tool?: { summary?: string; output?: string } }[];
            const matches = all.flatMap((item, at) => {
              if (!needle || item.kind === "peer" || (item.for && !item.shared)) return [];
              const field = [["text", item.text], ["summary", item.tool?.summary], ["output", item.tool?.output]].find(([, text]) => text?.toLowerCase().includes(needle));
              if (!field) return [];
              const end = at + 8;
              return [{ id: item.id, kind: item.kind, field: field[0], snippet: String(field[1]).slice(0, 120), ...(item.at ? { at: item.at } : {}), ...(end < all.length ? { before: String(end) } : {}) }];
            });
            return matches;
          };
          if (frame.all === true) {
            mock.searchCalls.push({ session: "*", query });
            const seats = [...transcripts.keys()].sort().map((session) => {
              const matches = search(session);
              return { session, reader: "claude", matches, total: matches.length };
            });
            send(socket, { type: "transcript_search", id: frame.id, query, seats, updated_at: new Date().toISOString() });
            return;
          }
          const session = String(frame.session);
          mock.searchCalls.push({ session, query });
          const matches = search(session);
          send(socket, { type: "transcript_search", id: frame.id, session, reader: "claude", query, matches, total: matches.length, updated_at: new Date().toISOString() });
          return;
        }
        case "media_read": {
          const id = String(frame.media_id);
          const file = shared.get(id);
          const offset = Number(frame.offset ?? 0);
          const length = Number(frame.length ?? 0);
          mock.mediaReads.push({ media: id, offset, length });
          if (!file || file.unreadable) return void send(socket, { type: "error", id: frame.id, reason: "media_unknown", error: "no such file" });
          const slice = file.bytes.subarray(offset, offset + length);
          send(socket, { type: "media_data", id: frame.id, media_id: id, offset, size: file.bytes.length, eof: offset + slice.length >= file.bytes.length, data: slice.toString("base64") });
          return;
        }
        case "roster":
          send(socket, { type: "roster", id: frame.id, roster });
          return;
        case "attach":
          if (!seat) return;
          if (typeof frame.rows === "number" && typeof frame.cols === "number") {
            seat.boxes.set(socket, { rows: frame.rows, cols: frame.cols });
            lastBox.set(seat.spec.name, { rows: frame.rows, cols: frame.cols });
          }
          mock.attachCalls.push({ session: seat.spec.name, replay: frame.replay === true, ...(typeof frame.offset === "number" ? { offset: frame.offset } : {}) });
          // A client that names an offset it has drawn up to is owed nothing more.
          if (options.offsets && typeof frame.offset === "number" && frame.offset >= (seat.sent.get(socket) ?? 0)) return;
          // A watch without a box (the activity monitor) takes no replay.
          if (frame.replay) draw(seat, socket, true);
          return;
        case "detach":
          seat?.boxes.delete(socket);
          return;
        case "focus":
          if (frame.session) focused.push(frame.session);
          return;
        case "resize":
          if (seat && typeof frame.rows === "number" && typeof frame.cols === "number") {
            seat.boxes.set(socket, { rows: frame.rows, cols: frame.cols });
            lastBox.set(seat.spec.name, { rows: frame.rows, cols: frame.cols });
            draw(seat, socket);
          }
          return;
        case "feedback_image": {
          mock.feedbackFrames.push("feedback_image");
          const token = `tok-${(stagedCount += 1)}`;
          staged.set(token, Buffer.from(String(frame.data ?? ""), "base64"));
          send(socket, { type: "feedback_image_saved", id: frame.id, image: token });
          return;
        }
        case "feedback": {
          mock.feedbackFrames.push("feedback");
          if (feedbackRefusal) {
            const reason = feedbackRefusal;
            feedbackRefusal = null;
            send(socket, { type: "error", id: frame.id, code: 6, error: "refused", reason });
            return;
          }
          const tokens = Array.isArray(frame.images) ? (frame.images as string[]) : [];
          if (tokens.some((token) => !staged.has(token))) {
            send(socket, { type: "error", id: frame.id, code: 6, error: "refused", reason: "image_expired" });
            return;
          }
          mock.feedbacks.push({ text: String(frame.text ?? ""), screen: (frame.screen ?? {}) as Record<string, unknown>, images: tokens.map((token) => staged.get(token)!) });
          send(socket, { type: "feedback_saved", id: frame.id, record: `2026-11-11-0000-${String(mock.feedbacks.length).padStart(4, "0")}` });
          return;
        }
        case "image_upload": {
          if (!seat) return;
          if (uploadRefusal) {
            send(socket, { type: "error", id: frame.id, code: 6, error: "refused", reason: uploadRefusal });
            return;
          }
          mock.uploads.push({ session: seat.spec.name, bytes: Buffer.from(String(frame.data ?? ""), "base64") });
          const path = `/tmp/aterm/images/${seat.spec.name}-1/upload-${mock.uploads.length}.png`;
          held.set(path, mock.uploads.at(-1)!.bytes);
          send(socket, { type: "image_uploaded", id: frame.id, session: frame.session, path });
          return;
        }
        // COI-4928's contract: pieces in order, a path on the last one.
        case "file_upload": {
          const known = partial.get(String(frame.upload_id ?? ""));
          if (frame.abort) {
            if (known) mock.fileAborts.push(known.name);
            partial.delete(String(frame.upload_id));
            send(socket, { type: "file_uploaded", id: frame.id, upload_id: frame.upload_id, offset: 0 });
            return;
          }
          if (!seat) return;
          const refuse = (reason: string) => send(socket, { type: "error", id: frame.id, code: 6, error: "refused", reason });
          if (uploadRefusal) return refuse(uploadRefusal);
          if (!known && frame.upload_id) return refuse("upload_unknown");
          const uploadId = known ? String(frame.upload_id) : `up-${partial.size + mock.fileUploads.length + 1}`;
          const file = known ?? { name: String(frame.name), size: Number(frame.size), pieces: [] as Buffer[], held: 0 };
          if (file.size > (options.files ?? 0)) return refuse("too_large");
          if (Number(frame.offset) !== file.held) return refuse("bad_offset");
          const piece = Buffer.from(String(frame.data ?? ""), "base64");
          file.pieces.push(piece);
          file.held += piece.length;
          partial.set(uploadId, file);
          let path: string | undefined;
          if (file.held === file.size) {
            partial.delete(uploadId);
            mock.fileUploads.push({ session: seat.spec.name, name: file.name, bytes: Buffer.concat(file.pieces) });
            path = `/tmp/aterm/images/${seat.spec.name}-1/${mock.fileUploads.length}-${file.name.replace(/[^A-Za-z0-9._-]+/g, "-")}`;
          }
          send(socket, { type: "file_uploaded", id: frame.id, session: frame.session, upload_id: uploadId, offset: file.held, ...(path ? { path } : {}) });
          return;
        }
        // The daemon's rule: only a file directly in the seat's directory. No scaling.
        case "image_thumb": {
          const session = String(frame.session ?? "");
          const path = String(frame.path ?? "");
          mock.thumbReads.push({ session, path, full: frame.full === true });
          const dir = `/tmp/aterm/images/${session}-1/`;
          const reason = !path.startsWith(dir) || path.slice(dir.length).includes("/") ? "bad_path" : held.has(path) ? null : "image_gone";
          if (reason) send(socket, { type: "error", id: frame.id, code: 6, error: "refused", reason });
          else send(socket, { type: "image_thumb", id: frame.id, session, path, data: held.get(path)!.toString("base64") });
          return;
        }
        case "compose": {
          const sendId = String(frame.send_id ?? "");
          composeFrames.push(sendId);
          if (!seat) return void send(socket, { type: "error", id: frame.id, error: `no seat is named ${frame.session}` });
          const body = String(frame.body ?? "").trim();
          const known = composed.get(sendId);
          if (known && known.body !== body) return void send(socket, { type: "error", id: frame.id, error: "send_id already names another message" });
          if (!known) {
            composed.set(sendId, { body, state: receipt });
            composes.push({ session: seat.spec.name, body, sendId, paths: (frame.paths as string[] | undefined) ?? [] });
            if (receipt === "queued") typedBy.set(seat.spec.name, [...(typedBy.get(seat.spec.name) ?? []), body, "\r"]);
          }
          // The link dies right after the daemon read it, so no receipt arrives.
          if (withholding) silent.add(socket);
          else send(socket, { type: "composed", id: frame.id, session: seat.spec.name, send_id: sendId, duplicate: Boolean(known), message: { id: sendId, from: "composer", target: seat.spec.name, state: composed.get(sendId)!.state, ...(receiptReason ? { reason: receiptReason } : {}) } });
          return;
        }
        case "input": {
          if (!seat) return;
          const text = Buffer.from(String(frame.data ?? ""), "base64").toString("utf8");
          const inputId = typeof frame.input_id === "string" ? frame.input_id : undefined;
          inputIdsHeard.push(inputId);
          // The daemon types a repeated id once, as aterm/daemon_inputid.go does.
          if (inputId && options.inputId) {
            if (inputIdsTyped.has(inputId)) return;
            inputIdsTyped.add(inputId);
          }
          typedBy.set(seat.spec.name, [...(typedBy.get(seat.spec.name) ?? []), text]);
          if (seat.scene.input?.(text)) redraw(seat);
          return;
        }
        case "spawn": {
          if (frame.kind !== "terminal") return;
          const name = addShell(String(frame.label ?? ""));
          send(socket, { type: "spawned", id: frame.id, session: name });
          broadcast(sessionsFrame());
          return;
        }
        case "launch": {
          const role = String(frame.role);
          const seatKey = String(frame.seat ?? "claude");
          mock.launches.push({ role, seat: seatKey });
          send(socket, { type: "launched", id: frame.id, role });
          // The window opens on the host, then the seat shows up in the next listing.
          const identity = "New-Seat";
          setTimeout(() => {
            add({ name: `${role}-new-seat`, role, identity, seat: seatKey, ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" });
            broadcast(sessionsFrame());
          }, options.launchDelayMs ?? 400);
          return;
        }
        case "page_dismiss":
        case "page_dismissals_merge": {
          if (!unlocked.has(socket)) return void send(socket, { type: "error", id: frame.id, error: "unlock this device before it dismisses a page", reason: "passkey_required" });
          if (frame.type === "page_dismiss") dismissalSet.set(String(frame.page_id), { page_id: String(frame.page_id), at: new Date().toISOString(), dismissed: frame.dismissed !== false });
          else
            for (const each of (frame.dismissals ?? []) as MockDismissal[]) {
              const held = dismissalSet.get(each.page_id);
              if (!held || Date.parse(each.at) > Date.parse(held.at)) dismissalSet.set(each.page_id, each);
            }
          send(socket, dismissalsFrame(frame.id));
          for (const other of clients) if (other !== socket) send(other, dismissalsFrame());
          return;
        }
        case "secret_answer":
        case "secret_cancel": {
          const row = secretRows.get(String(frame.ask_id));
          if (!row) return void send(socket, { type: "error", id: frame.id, code: 3, error: "no pending secret ask" });
          if (frame.type === "secret_answer") {
            if (frame.secret === "refuse-me") return void send(socket, { type: "error", id: frame.id, error: "the secret was not stored: AccessDeniedException" });
            stored[String(row.path)] = String(frame.secret);
          }
          secretRows.delete(String(frame.ask_id));
          send(socket, { type: frame.type === "secret_answer" ? "secret_stored" : "secret_cancelled", id: frame.id, ask_id: frame.ask_id });
          broadcast({ type: "secret_settled", ask_id: frame.ask_id });
          return;
        }
        case "notify_log": {
          const pings = noticeLog.map((each) => each.frame).reverse();
          return void send(socket, { type: "notify_log", id: frame.id, pings, seen: noticeLog.filter((each) => each.seen).map((each) => each.id) });
        }
        case "notice_seen": {
          const kept = noticeLog.find((each) => each.id === frame.notify_id);
          if (kept) kept.seen = true;
          mock.noticesSeen.push(String(frame.notify_id));
          send(socket, { type: "notice_seen", id: frame.id, unseen: unseenNotices() });
          if (kept) for (const other of clients) if (other !== socket) send(other, { type: "notice_seen", unseen: unseenNotices() });
          return;
        }
        case "note_dismiss": {
          if (!unlocked.has(socket)) return void send(socket, { type: "error", id: frame.id, error: "unlock this device before it dismisses a note", reason: "passkey_required" });
          const at = noteRows.findIndex((each) => each.id === frame.note_id);
          if (at >= 0) noteRows.splice(at, 1);
          send(socket, notesFrame(frame.id));
          if (at >= 0) for (const other of clients) if (other !== socket) send(other, notesFrame());
          return;
        }
        case "pin":
        case "pins_merge": {
          if (!options.pins) return void send(socket, { type: "error", id: frame.id, error: `unknown frame ${frame.type}` });
          if (!unlocked.has(socket)) return void send(socket, { type: "error", id: frame.id, reason: "passkey_required", error: "unlock this device first" });
          const drop = (name: string) => ((pinSet.pinned = pinSet.pinned.filter((each) => each !== name)), (pinSet.unpinned = pinSet.unpinned.filter((each) => each !== name)));
          if (frame.type === "pin") {
            const name = String(frame.session);
            drop(name);
            (frame.pinned ? pinSet.pinned : pinSet.unpinned).push(name);
          } else {
            // The daemon's own choices win, and the device fills in the rest.
            const given = (frame.pins ?? {}) as { pinned?: string[]; unpinned?: string[] };
            const known = new Set([...pinSet.pinned, ...pinSet.unpinned]);
            for (const name of given.pinned ?? []) if (!known.has(name)) pinSet.pinned.push(name);
            for (const name of given.unpinned ?? []) if (!known.has(name)) pinSet.unpinned.push(name);
          }
          send(socket, pinsFrame(frame.id));
          for (const other of clients) if (other !== socket) send(other, pinsFrame());
          return;
        }
        case "close": {
          const target = String(frame.target);
          mock.closes.push(target);
          const [name, ref] = target.split("@");
          const seat = live.get(name ?? "");
          // A shell is closed by its bare name, as the client sends it.
          if (!seat || (seat.spec.ref !== ref && !shells.has(seat.spec.name))) return void send(socket, { type: "error", id: frame.id, error: `${target} names no live session` });
          if (seat.spec.refuse_close) return void send(socket, { type: "error", id: frame.id, error: seat.spec.refuse_close });
          if (frame.force) mock.forced.push(target);
          else if (seat.spec.unpushed) return void send(socket, { type: "error", id: frame.id, reason: "unpushed_work", error: `${seat.spec.identity} holds commits on no remote.` });
          closed.set(target, seat.spec);
          shells.delete(seat.spec.name);
          live.delete(seat.spec.name);
          broadcast(sessionsFrame());
          send(socket, { type: "closed", id: frame.id, session: seat.spec.name, code: 0 });
          return;
        }
        case "auto_resume": {
          const name = String(frame.session), on = frame.auto_resume === true;
          const one = live.get(name);
          if (!one) return void send(socket, { type: "error", id: frame.id, error: `no seat is named ${name}` });
          mock.autoResumes.push({ session: name, on });
          one.spec = { ...one.spec, auto_resume: on || undefined };
          broadcast(sessionsFrame());
          send(socket, { type: "auto_resume", id: frame.id, session: name, auto_resume: on });
          return;
        }
        case "reload": {
          const target = String(frame.target);
          mock.reloads.push(target);
          const name = target.split("@")[0]!;
          setTimeout(() => send(socket, { type: "reloaded", id: frame.id, session: name, state: "idle", text: `${name} is back on its conversation and idle.` }), 300);
          return;
        }
        case "dismiss_notice": {
          // As the daemon does: close the warning, push the roster, then answer.
          const name = String(frame.session), text = String(frame.text ?? "");
          mock.noticeDismissals.push({ session: name, text });
          const seat = live.get(name);
          if (!seat) return void send(socket, { type: "error", id: frame.id, error: `no live session named ${name}` });
          const left = (seat.spec.notices ?? []).filter((notice) => text !== "" && notice.text !== text);
          seat.spec = { ...seat.spec, notices: left.length ? left : undefined };
          broadcast(sessionsFrame());
          send(socket, { type: "notice_dismissed", id: frame.id, session: name });
          return;
        }
        case "approvals":
          send(socket, { type: "approvals", id: frame.id, approvals: [...approvals.values()] });
          return;
        case "approval_begin": {
          const one = approvals.get(String(frame.approval_id));
          if (!one) return void send(socket, { type: "error", id: frame.id, error: "no approval with that id is waiting, it was settled or it expired", reason: "approval_expired" });
          const sudo = one.kind === "sudo" ? { approve_challenge: "APPROVE-CHALLENGE" } : {};
          send(socket, { type: "approval_options", id: frame.id, approval_id: one.id, challenge: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", ...sudo });
          return;
        }
        case "approval_answer": {
          const one = approvals.get(String(frame.approval_id));
          if (!one) return void send(socket, { type: "error", id: frame.id, error: "no approval with that id is waiting, it was settled or it expired", reason: "approval_expired" });
          mock.approvalAnswers.push({ approval_id: one.id, approve: frame.approve === true, ...(frame.key_id ? { key_id: String(frame.key_id), signature: String(frame.signature) } : {}), ...(frame.credential ? { credential: frame.credential } : {}) });
          approvals.delete(one.id);
          send(socket, { type: "approval_settled", id: frame.id, approval_id: one.id, approve: frame.approve === true });
          broadcast({ type: "approvals", approvals: [...approvals.values()] });
          return;
        }
        case "reopen": {
          const target = String(frame.target);
          mock.reopens.push(target);
          const spec = closed.get(target);
          if (!spec) return void send(socket, { type: "error", id: frame.id, error: "no conversation is on record for that seat" });
          send(socket, { type: "reopened", id: frame.id, role: spec.role, seat: spec.seat });
          setTimeout(() => {
            add({ ...spec, name: `${spec.name}-2`, ref: `${spec.ref ?? "0"}2`.slice(0, 8) });
            broadcast(sessionsFrame());
          }, 300);
          return;
        }
        case "answer":
          mock.answers.push({ ask_id: String(frame.ask_id), picks: frame.picks as number[], ...(frame.text ? { text: String(frame.text) } : {}) });
          broadcast({ type: "asked", ask_id: frame.ask_id, state: "answered", picks: frame.picks, ...(frame.text ? { text: frame.text } : {}) });
          return;
        case "cancel_ask":
          mock.answers.push({ ask_id: String(frame.ask_id), cancelled: true });
          broadcast({ type: "asked", ask_id: frame.ask_id, state: "cancelled" });
          return;
        default:
          // A frame this daemon does not model. Say so in its own words, never silence.
          send(socket, { type: "error", id: frame.id, error: `the test bed daemon does not model ${frame.type}` });
      }
    });
  });

  const server: Server = createServer(serve);
  server.on("upgrade", (request, socket, head) => {
    dials += 1;
    // A stopped daemon refuses at once. A dead path takes the SYN and answers nothing.
    if (dialMode === "refuse" || refusals > 0) {
      refusals = Math.max(0, refusals - 1);
      return void socket.destroy();
    }
    if (dialMode === "hang") {
      hung.add(socket);
      return;
    }
    wss.handleUpgrade(request, socket, head, (ws) => wss.emit("connection", ws, request));
  });
  await new Promise<void>((resolve) => server.listen(options.port ?? 0, "127.0.0.1", resolve));
  const address = server.address();
  const port = typeof address === "object" && address ? address.port : 0;

  return {
    url: `http://127.0.0.1:${port}`,
    typed: (session) => typedBy.get(session) ?? [],
    inputIds: inputIdsHeard,
    boxOf: (session) => lastBox.get(session),
    idleMs: () => Date.now() - lastFrameAt,
    answers: mock.answers,
    launches: mock.launches,
    closes: mock.closes,
    forced: mock.forced,
    reopens: mock.reopens,
    reloads: mock.reloads,
    autoResumes: mock.autoResumes,
    noticeDismissals: mock.noticeDismissals,
    approvalAnswers: mock.approvalAnswers,
    browserCalls: mock.browserCalls,
    pushCalls: mock.pushCalls,
    sceneOf: (session) => live.get(session)?.scene,
    holdWide(session, cols) {
      const seat = live.get(session);
      if (!seat) throw new Error(`no seat named ${session}`);
      seat.wideCols = cols;
      redraw(seat);
    },
    holdBox(session, box) {
      const seat = live.get(session);
      if (!seat) throw new Error(`no seat named ${session}`);
      seat.held = box ?? undefined;
      redraw(seat);
    },
    capRows(session, rows) {
      const seat = live.get(session);
      if (!seat) throw new Error(`no seat named ${session}`);
      seat.capRows = rows;
      redraw(seat);
    },
    setScene(session, scene) {
      const seat = live.get(session);
      if (!seat) throw new Error(`no seat named ${session}`);
      seat.scene = scene;
      redraw(seat);
    },
    patchSession(session, patch) {
      const seat = live.get(session);
      if (!seat) throw new Error(`no seat named ${session}`);
      Object.assign(seat.spec, patch);
      broadcast(sessionsFrame());
    },
    setLastReply(session, reply) {
      const seat = live.get(session);
      if (!seat) throw new Error(`no seat named ${session}`);
      Object.assign(seat.spec, { last_reply: reply.text.split("\n")[0], last_reply_text: reply.text, last_reply_age_seconds: reply.ageSeconds ?? 0, last_reply_truncated: reply.truncated === true });
      broadcast(sessionsFrame());
    },
    push: broadcast,
    keepNotice: (notify) => {
      noticeLog.push({ frame: notify, id: String(notify.id), seen: false });
      broadcast({ type: "notify", notify });
    },
    noticesSeen: mock.noticesSeen,
    loadPage(session, page) {
      closedPages.delete(session);
      pages.set(session, { holder: pages.get(session)?.holder ?? null, ...page });
      tellWatchers(session);
    },
    agentActs(session, page) {
      if (pages.get(session)?.holder) return false;
      closedPages.delete(session);
      pages.set(session, { holder: null, ...page });
      tellWatchers(session);
      return true;
    },
    setStalled(session, stalled) {
      const page = pages.get(session);
      if (!page || !!page.stalled === stalled) return;
      page.stalled = stalled;
      tellWatchers(session);
    },
    dismissalsNow: () => [...dismissalSet.values()],
    addNote(note) {
      const id = `note${String(noteRows.length + 1).padStart(4, "0")}${Math.random().toString(36).slice(2, 8)}`;
      noteRows.push({ id, session: note.session ?? "eng-platform-beetle-ox", role: note.role ?? "eng-platform", identity: note.identity ?? "Beetle-Ox", text: note.text, at: note.at ?? new Date().toISOString() });
      if (options.notes) broadcast(notesFrame());
      return id;
    },
    notesNow: () => [...noteRows].reverse().map((each) => each.id),
    askSecret(ask) {
      const id = `secret${secretRows.size + 1}${Math.random().toString(36).slice(2, 8)}`;
      const row = { id, session: "eng-platform-beetle-ox", from: ask.from ?? "eng-platform Beetle-Ox", path: ask.path, note: ask.note ?? "", asked: new Date().toISOString() };
      secretRows.set(id, row);
      if (options.secrets) broadcast({ type: "secret_ask", secret_ask: row });
      return id;
    },
    secretsStored: () => ({ ...stored }),
    decidePage(pageId, dismissed) {
      dismissalSet.set(pageId, { page_id: pageId, at: new Date().toISOString(), dismissed });
      broadcast(dismissalsFrame());
    },
    forgetDismissals: () => dismissalSet.clear(),
    addArtifact(session, artifact) {
      const frame = { type: "artifact", session, artifact };
      artifactFrames.set(String(artifact.id), frame);
      broadcast(frame);
    },
    closeArtifact(session, id) {
      artifactFrames.delete(id);
      stores.delete(id);
      broadcast({ type: "artifact_closed", session, artifact_id: id });
    },
    storeOf(page) {
      return Object.fromEntries([...(stores.get(page)?.entries.values() ?? [])].filter((entry) => entry.value !== null).map((entry) => [entry.key, entry.value]));
    },
    seatWrite(page, key, value) {
      storePut(page, key, value, "seat");
    },
    pinsNow() {
      return { pinned: [...pinSet.pinned], unpinned: [...pinSet.unpinned] };
    },
    lockAll() {
      unlocked.clear();
      broadcast({ type: "typing", typing: { allowed: false, reason: "passkey_required", device_key: "enrolled" } });
    },
    unlockAll() {
      for (const socket of clients) unlocked.add(socket);
      broadcast({ type: "typing", typing: { allowed: true } });
    },
    endSession(session) {
      live.delete(session);
      broadcast(sessionsFrame());
    },
    addSession(spec) {
      add(spec);
      broadcast(sessionsFrame());
    },
    addTerminal(label, scene) {
      const name = addShell(label, scene);
      broadcast(sessionsFrame());
      return name;
    },
    dropClients() {
      for (const socket of clients) socket.close();
    },
    silenceClients() {
      for (const socket of clients) silent.add(socket);
    },
    dials(mode) {
      dialMode = mode;
    },
    composes,
    composeFrames,
    withholdReceipts(on) {
      withholding = on;
    },
    receiptState(state, reason) {
      receipt = state;
      receiptReason = reason;
    },
    refuseNext(count) {
      refusals = count;
    },
    dialCount: () => dials,
    heard,
    focused,
    resumes: mock.resumes,
    enrollCodes: mock.enrollCodes,
    uploads: mock.uploads,
    fileUploads: mock.fileUploads,
    fileAborts: mock.fileAborts,
    thumbReads: mock.thumbReads,
    attachCalls: mock.attachCalls,
    publishedReplies: mock.publishedReplies,
    publishedMisses: mock.publishedMisses,
    setSeatFiles: (session, repos) => void seatRepos.set(session, repos),
    refuseSeatFiles: (reason) => void (seatFileRefusal = reason),
    seatFileReads,
    transcriptCalls: mock.transcriptCalls,
    searchCalls: mock.searchCalls,
    previewCalls: mock.previewCalls,
    pageFinds: mock.pageFinds,
    linkCalls: mock.linkCalls,
    linearCalls: mock.linearCalls,
    setTranscript: (session, items) => void transcripts.set(session, items),
    appendTranscript: (session, items) => void transcripts.set(session, [...(transcripts.get(session) ?? []), ...items]),
    refuseTranscript: (session, reason) => void (reason ? transcriptRefusals.set(session, reason) : transcriptRefusals.delete(session)),
    holdTranscript: (session, ms) => void (ms > 0 ? transcriptHolds.set(session, ms) : transcriptHolds.delete(session)),
    mediaReads: mock.mediaReads,
    shareMedia(session, file, options) {
      const id = `media-${shared.size + 1}`;
      shared.set(id, { session, ...file, at: Date.now() });
      for (const socket of clients) send(socket, options?.focus ? { ...mediaFrame(id), focus: true } : mediaFrame(id));
      return id;
    },
    closeMedia(session, id) {
      shared.delete(id);
      for (const socket of clients) send(socket, { type: "media_closed", session, media_id: id });
    },
    feedbacks: mock.feedbacks,
    feedbackFrames: mock.feedbackFrames,
    refuseFeedbackOnce(reason) {
      feedbackRefusal = reason;
    },
    expireFeedbackImages() {
      staged.clear();
    },
    hostImage(path, bytes) {
      held.set(path, bytes);
    },
    refuseUploads(reason) {
      uploadRefusal = reason;
    },
    endResumeWindow: () => proofs.clear(),
    openApproval(spec = {}) {
      const id = spec.id ?? `ap${approvals.size + 1}`;
      approvals.set(id, { id, kind: spec.kind ?? "passkey-enroll", what: spec.what ?? "Mint a passkey enrollment code that expires in 10 minutes", host: spec.host ?? "this Mac", asker: spec.asker ?? "Imp-Dragonfly", expires: new Date(Date.now() + (spec.expiresInMs ?? 300_000)).toISOString() });
      broadcast({ type: "approvals", approvals: [...approvals.values()] });
      return id;
    },
    async stop() {
      for (const socket of clients) socket.terminate();
      for (const socket of hung) socket.destroy();
      wss.close();
      await new Promise<void>((resolve) => server.close(() => resolve()));
    },
  };
}

function withoutScene(spec: SessionSpec): Record<string, unknown> {
  const { scene: _scene, activity_age_seconds: age, last_reply_text: _text, last_reply_age_seconds: replyAge, last_reply_truncated: _cut, ...view } = spec;
  return {
    ...view,
    ...(spec.activity && age !== undefined ? { activity_at: new Date(Date.now() - age * 1000).toISOString() } : {}),
    ...(spec.last_reply && replyAge !== undefined ? { last_reply_at: new Date(Date.now() - replyAge * 1000).toISOString() } : {}),
  };
}

function serve(_request: IncomingMessage, response: ServerResponse): void {
  // A probe of the address still gets an answer, though no page is served.
  response.writeHead(200, { "content-type": "text/html" });
  response.end("<!doctype html><title>mock</title>");
}
