import { AccountsClient, AccountsError, type PasskeyInfo } from "./accounts";
import { nextUnseen } from "./activity";
import { newSendId } from "./compose";
import { limitOver } from "./usage-limit";
import { BrokerClient, type BrokerDaemon } from "./broker";
import { PageStoreRefused } from "./page-bridge";
import { hostNameProblem } from "./host-name";
import { BUILT_HOST, EXTERNAL, IN_APP, PLACE, type Place } from "./build";
import { SEAT_MARK } from "./brand";
import { recordShown } from "./conn-log";
import { bridge } from "./device-key";
import { type AttentionSettings, loadAttention, storeAttention } from "./attention";
import { chime, unlock, watchBlocked } from "./chime";
import { brokeredFor } from "./brokered";
import { brokeredToAsk } from "./machine-seats";
import { machineRows } from "./machine-rows";
import { accountPath, machineFor, type AccountPath } from "./account-path";
import { APP_RETURN, HandoffError, isHandoffReturn, readReturn, startHandoff } from "./handoff";
import { nativeTokenStore } from "./kept-session";
import { browserSessionHost, trackRestore } from "./web-session";
import { nativeCore } from "./native-notify";
import { heardSeen, noticeRead, noticesHeld, onNoticeSeen, pendingSeen, recordNotice } from "./notices.svelte";
import { recordLog, recordPush } from "./pushlog.svelte";
import { nativeProofStore } from "./resume-store";
import { systemBrowser, type SystemBrowser } from "./system-browser";
import { DaemonHost, DEFAULT_DAEMON_URL, askForPage, hostLabel, probe, listSeats, type UnlockAsk } from "./daemon-host";
import { DIRECT_GRACE_MS, directCandidate, pickPath } from "./direct-path";
import { discover, foundKinds, listedAddresses, newFoundHosts, staleFoundHosts } from "./discovery";
import { dropPage, keepPage } from "./page-link";
import { keptAddress, publishedAddress } from "./page-open";
import type { MachineKind } from "./machine-kind";
import { decisions, dismissRows, noteSeatEnded, pageMemory, restoreRow, takeDismissals } from "./page-dismissals.svelte";
import { addToShelf, removeFromShelf, unseenCount, type MediaItem } from "./media";
import { upsertMessage } from "./messages";
import { askerLine, askTitle, oldestAsk, pointerSeatOf } from "./relay";
import { askScope, cardMemo, memoKey } from "./card-memo.svelte";
import { choiceFromAsk } from "./choices";
import { deadSeatsFrom, MockHost, noticesFrom, terminalModeFrom } from "./mock-host";
import { noticeKey } from "./harness-state";
import { diagnose } from "./reach";
import { PAGE_REMOVED, type PageEntry, type PageFinding, PagesClient, PagesError, type PublicLink, type ShareRequest } from "./treehouse-pages";
import { Recheck } from "./recheck";
import type { View } from "./mcp-apps";
import type { SharedBrowser } from "./screencast";
import { parseHostInput, startingHosts, storeSavedHosts } from "./saved-hosts";
import type { Ask, AskOutcome, DeadSeat, Host, HostConnection, HostNode, LaunchState, Link, Note, Notify, PageDecision, PageViewCount, PeerMessage, ReloadState, ReplyReceipt, SeatArtifact, SecretAsk, Session, StashedDraft } from "./protocol";
import { seatsNeedingKai, type NeedsKai } from "./needs-kai";
import type { StagedLine } from "./staged";
import { closedWords, fullyIdle } from "./idle-close";
import { flipHidden, loadHidden, splitHidden, storeHidden } from "./hidden-roles";
import { groupSeats } from "./overview";
import { hashOf, parseHash, routeOf, sameRoute, type Route } from "./route";
import { hostRunning, nameSeats, orderSessions, splitSessions } from "./sessions";
import { pageStep, pageTo } from "./seat-paging";
import type { Widget } from "./widgets";
import { syncHomeWidgets } from "./home-widgets";
import { flipPin, isPinned, loadPins, markMerged, mergedHosts, storePins, type Pins } from "./pins";
import type { ResumeState } from "./resume";
import type { Role } from "./roster";
import { applyList, claim, loadClosed, loadSeats, NO_ANSWER, OPEN_TIMEOUT_MS, recordExit, storeClosed, storeSeats, terminalFor, type Support, type TerminalEntry } from "./terminals";
import { treehouseConfig } from "./treehouse";
import { Refusal, TYPING_OPEN, type Typing, needsPasskey } from "./typing";
import { offer, pageLabel, type OpenedPage } from "./pages";
import { loadSeen, saveSeen, withSeen } from "./page-news";
import { forgetPageRef, notePageClosed } from "./page-ref.svelte";
import { isClaudeSignIn } from "./sign-in-pages";
import { loadLastOpen, storeLastOpen, type LastOpen } from "./last-open";
import { beginLaunch, newSeatFor, type PendingLaunch } from "./launch-follow";
import { loadKnownRoles, placementFailure, planPlacement, storeKnownRoles, type Passed } from "./placement";
import { markDropped, markLost, noteReceipt } from "./pending-sends.svelte";
import { closeRecord, linear as linearScreen } from "./linear.svelte";
import { resend } from "./send-outbox";
import { cacheKey } from "./transcript-cache";

// Treehouse accounts and the broker, when this build names both. Otherwise none of this.
const treehouse = treehouseConfig();
const appCore = IN_APP ? nativeCore() : null;
const appProofs = appCore ? nativeProofStore(appCore) : undefined;
// Only a hosted page on the hop keeps the cookie. An app keeps its own store.
const webSession = treehouse?.sessionUrl && treehouse.hop && !IN_APP && !appCore ? browserSessionHost(treehouse.sessionUrl) : undefined;
const accountsClient = treehouse ? new AccountsClient({ baseUrl: treehouse.accountsUrl, store: appCore ? nativeTokenStore(appCore) : undefined, web: webSession }) : null;
const brokerClient = treehouse && accountsClient ? new BrokerClient({ baseUrl: treehouse.brokerUrl, accessToken: () => accountsClient.accessToken() }) : null;
const BROKER_PREFIX = "broker:";
// What a press of "Unlock with your account" still owes, kept across the sign-in hop.
const THROUGH_KEY = "treehouse.unlock-through.v1";
const pagesClient = treehouse?.pagesUrl && accountsClient ? new PagesClient({ baseUrl: treehouse.pagesUrl, readToken: (fresh) => accountsClient.pagesToken(fresh), shareToken: (fresh) => accountsClient.shareToken(fresh) }) : null;
// Where a browser opens this client. A browser build is already at it (COI-4965).
const CLIENT_ADDRESS = treehouse?.clientUrl ?? (!IN_APP && treehouse?.pagesUrl && typeof location !== "undefined" ? location.origin + import.meta.env.BASE_URL : null);

/** The coilyco.dev build: no daemon serves the page, so hosts are added by hand. */

function savedHost(saved: { label: string; address: string }): Host {
  return { id: `saved:${saved.address}`, label: saved.label, address: saved.address, kind: "daemon", status: { kind: "checking" } };
}

/** A phone on its side: too short to read the desktop layout in.
 *  A short desktop window has a fine pointer, so it keeps its layout. */
const READING = "(orientation: landscape) and (max-height: 500px) and (pointer: coarse)";
export const layout = $state({ reading: typeof matchMedia === "function" && matchMedia(READING).matches });
if (typeof matchMedia === "function") matchMedia(READING).addEventListener("change", (event) => (layout.reading = event.matches));

export const app = $state({
  hosts: [
    ...(EXTERNAL ? [] : [{ id: "local", label: hostLabel(location, import.meta.env.DEV), address: DEFAULT_DAEMON_URL, kind: "daemon", status: { kind: "checking" } } as Host]),
    ...startingHosts(BUILT_HOST).map(savedHost),
    // `just dev` only. A production build drops the row and the mock with it.
    ...(import.meta.env.DEV ? [{ id: "mock", label: "Mock host", address: "scripted, dev only", kind: "mock", status: { kind: "online", sessionCount: 4 } } as Host] : []),
  ] as Host[],
  selectedHostId: null as string | null,
  attachedHostId: null as string | null,
  connection: null as HostConnection | null,
  /** The signed-in account. `checking` is a page asking its cookie. */
  accounts: { configured: treehouse !== null, hop: treehouse?.hop ?? false, status: "signed-out" as "signed-out" | "signing-in" | "signed-in", name: "", error: "", listed: false, listError: "", restored: false, backFromAdd: false, checking: false, openedIn: null as { app: string; at: number } | null },
  /** The attached host is reached through the broker, so accounts unlocks it. */
  brokered: false,
  /** Whether the attached host answers. If not, the screen is its last known state. */
  // The link is down, even while the banner holds back saying so (COI-4828).
  linkDown: false,
  link: { state: "live" } as Link,
  /** A returning daemon is a newer build than this page, so a reload brings it. */
  newerBuild: false,
  /** Whether the daemon's guard lets this connection type. A mock host never refuses. */
  typing: TYPING_OPEN as Typing,
  /** The host lists device-key and this page has the app's plugin. */
  deviceKeyAvailable: false,
  /** A held unlock proof is out, or the daemon said it ended. Null otherwise. */
  resume: null as ResumeState | null,
  /** The welcome lists passkey. Reactive, which the connection's feature list is not. */
  passkeyAvailable: false,
  roles: [] as Role[],
  /** The last roster this device read, for a start with no host attached (COI-4101). */
  knownRoles: loadKnownRoles<Role>(),
  /** A start with no host picked, until a host takes it or every host passes. */
  placement: null as PlacementView | null,
  sessions: [] as Session[],
  messages: [] as PeerMessage[],
  /** The session on screen. Instances are peers, so selection is by session, not role. */
  selectedSession: null as string | null,
  /** A role picked to start, when no session is on screen. */
  selectedRole: null as string | null,
  notice: "",
  // What a keyboard page through seats lands on, for a screen reader (COI-3946).
  paged: "",
  /** Pages seats asked to open. A card offers each, and nothing moves until a click. */
  openedPages: [] as OpenedPage[],
  /** The page a click is loading into a seat's pane, until it holds control and loads. */
  pageToShow: null as { sessionId: string; url: string; since: number } | null,
  /** Seats whose sign-in card is up (COI-3679), which opens their authorize page. */
  signingIn: {} as Record<string, true>,
  /** The command each seat staged on its shell, until the line is run or cleared. */
  staged: {} as Record<string, StagedLine>,
  /** A stage for the seat on screen asks its Terminal tab forward, once. */
  stageFocus: null as { seat: string; n: number } | null,
  /** The file each seat last asked to bring up, until its panel shows it (COI-3895). */
  mediaFocus: {} as Record<string, { id: string; n: number }>,
  /** The page a seat last asked to bring up, until a seat's panel shows it (COI-3905). */
  pageFocus: null as { id: string; session: string; n: number } | null,
  launches: {} as Record<string, { state: LaunchState; text: string }>,
  /** Sessions that finished a turn while you were looking at another one. */
  unseen: {} as Record<string, boolean>,
  /** Whether the tab is on screen. The open seat is only "seen" while it is. */
  pageVisible: document.visibilityState === "visible",
  /** The opt-in cues, per browser. `soundBlocked` is the browser refusing audio. */
  alerts: { ...loadAttention(), soundBlocked: false } as AttentionSettings & { soundBlocked: boolean },
  /** ask_choice calls waiting on a person, by ask id. */
  asks: {} as Record<string, Ask>,
  /** Questions opened to the full card, by ask id. New ones start unopened (COI-5442). */
  askOpen: {} as Record<string, true>,
  /** When each waiting question reached this device, so the notice stack can order it. */
  askAt: {} as Record<string, number>,
  /** Questions that ended here, newest last, so the transcript shows what was picked. */
  askDone: [] as AskDone[],
  /** The control asking "Close it?" (row:id or view:id), and the last result. */
  /** Seats pinned and unpinned by a person on this device. */
  pins: loadPins(),
  /** The attached daemon's widgets (COI-4938). */
  widgets: [] as Widget[],
  /** Roles whose quiet seats this device keeps out of the list. */
  hiddenRoles: loadHidden(),
  closing: null as string | null,
  closeNote: "",
  /** What the note offers: close it anyway, or reopen what was closed. */
  closeAction: null as { kind: "force" | "reopen"; session: string; ref: string } | null,
  /** Dismisses out, by noticeKey, and the last refusal per seat (COI-4116). */
  noticeDismissing: {} as Record<string, boolean>,
  noticeRefusal: {} as Record<string, string>,
  /** Each seat's last reload and its result in words, by session (COI-3787). */
  reloads: {} as Record<string, { state: ReloadState; text: string }>,
  /** The words after a seat's last one-tap resume, by session (COI-4042). */
  resumes: {} as Record<string, string>,
  // Settings replaces the main panel until a seat, host or role is picked (COI-3521).
  settingsOpen: false,
  configurationOpen: false,
  /** The Linear screen (COI-5984), which replaces the main panel as Settings does. */
  linearOpen: false,
  /** The Notifications page, and the ping it is scrolled to (COI-6416). */
  notificationsOpen: false,
  notificationFocus: null as string | null,
  // The logo-only screen, reached from the overview's logo (COI-3518).
  logoHome: false,
  // The latest coordinator ping. Attention turns it into a chime and a notice.
  notify: null as Notify | null,
  // A notify no system notice showed, so the page says it itself.
  noticeToast: null as Notify | null,
  /** Pages seats put on her desk, by id. One marked waiting is a seat that needs her. */
  artifacts: {} as Record<string, SeatArtifact>,
  /** The page the reader has open, by id (COI-3330). Dropped with the host's pages. */
  pageOpen: null as string | null,
  /** The account's hosted pages, listed with every machine off (COI-3773). */
  hostedPages: {
    configured: pagesClient !== null,
    list: [] as PageEntry[],
    listed: false,
    listError: "",
    open: null as { page: string; title: string; url: string; expires: number; load: number; updated?: string; removed?: boolean } | null,
    opening: "",
    openError: "",
    /** The open page's public links (COI-5737). Off where the server says so. */
    share: { available: false, page: "", links: [] as PublicLink[], busy: false, error: "", findings: [] as PageFinding[], needsAck: false, expires: "7d" },
    /** Public link requests waiting on a card (COI-5733), empty where links are off. */
    requests: { list: [] as ShareRequest[], busy: "", error: "" },
  },
  /** What the attached daemon counted of each page a person opened (COI-5679). */
  pageViews: {} as Record<string, PageViewCount>,
  /** Which hosted pages this device opened or put away (COI-4646). */
  pagesSeen: loadSeen(),
  /** The notes each daemon holds, newest first, one set per host (COI-5213). */
  notes: {} as Record<string, Note[]>,
  /** Why the last note dismissal did not land, in words. Cleared by the next try. */
  noteNotice: "",
  /** The attached daemon's secret forms by id, and why a try was refused (COI-5710). */
  secrets: {} as Record<string, SecretAsk>,
  secretNotice: {} as Record<string, string>,
  /** Each daemon's stashed drafts, and why the last change to them was refused. */
  stash: {} as Record<string, StashedDraft[]>,
  stashNotice: "",
  /** What each seat shared, oldest first, and the last one looked at (COI-3458). */
  media: {} as Record<string, MediaItem[]>,
  mediaSeen: {} as Record<string, string | undefined>,
  /** Bumped when a person opens a seat with an ask, so its card takes the keyboard. */
  focusCard: 0,
  /** The seat whose card was asked for the keyboard. Spent once it has it. */
  focusAsk: null as string | null,
  /** The pending question a seat's panel shows, by ask id. The oldest if unset. */
  askShown: {} as Record<string, string>,
  /** The composer has focus. On a phone that is the soft keyboard being up. */
  composing: false,
  /** The soft keyboard is up over a seat, so the top notice stack folds. */
  keyboardUp: false,
  /** A seat's header band carries the notice stack, so the column's own stands down. */
  noticeInBand: false,
  /** What was typed and not sent, by seat, so a lock or a seat change never takes it. */
  drafts: {} as Record<string, string>,
  /** Why typed input was not taken. Stays until dismissed or the next send. */
  inputNotice: "",
  /** When the daemon last answered a seat's input with its lock (COI-4409). */
  inputLockedAt: {} as Record<string, number>,
  /** MCP Apps views by view id, newest last. */
  views: {} as Record<string, View>,
  /** Each seat's shared browser, by session id. */
  browsers: {} as Record<string, SharedBrowser>,
  /** Plain shells the host holds, tagged with the seat each sits beside. */
  terminals: [] as TerminalEntry[],
  /** Whether the host's welcome lists `web-push`, so the Web Push switch shows. */
  webPush: false,
  /** Counts welcomes, so a read of what the host can do reruns after each. */
  welcomes: 0,
  /** What the welcome said of feedback: kept here, or else the build it named. */
  feedbackHost: { arrived: false, has: false, version: undefined as string | undefined },
  /** Whether the host's welcome lists the terminal feature. Unknown until it arrives. */
  terminalSupport: "unknown" as Support,
  /** Terminal id to the seat it was opened beside. The host does not say. */
  terminalSeats: loadSeats(),
  /** The host's first terminal list has arrived, so an empty one means none. */
  terminalsLoaded: false,
  /** Seats whose terminal is being opened, and the host's reason when it would not. */
  terminalOpening: {} as Record<string, true>,
  terminalRefusals: {} as Record<string, string>,
  // A refusal a passkey lifts, and what the unlock said when it failed.
  terminalUnlock: {} as Record<string, "ready" | "asking">,
  terminalUnlockNote: {} as Record<string, string>,
  /** Seats Kai closed a terminal for, so opening their tab does not bring it back. */
  terminalClosed: loadClosed(),
  /** The attached host's kind. Null until named, and from a daemon without it. */
  machineKind: null as MachineKind | null,
});

// Ids Kai closed: they leave the list on purpose, so they are not an ended shell.
const dismissed = new Set<string>();
// "Back" is said once and then leaves, so the line does not outlive the news.
const RESTORED_MS = 5000;
let restoredTimer: ReturnType<typeof setTimeout> | undefined;

// A routine daemon restart redials and resumes the unlock in seconds, plus launchd's
// up-to-10 s throttle on a Mac. Inside this window a drop shows nothing (COI-4029).
export const QUIET_REDIAL_MS = 12_000;
let quiet: { timer: ReturnType<typeof setTimeout>; held: Link | null; redialed: boolean } | null = null;

/** Ends the quiet window, showing `show`, or nothing when the redial came back whole. */
function endQuiet(show: Link | null): void {
  if (!quiet) return;
  clearTimeout(quiet.timer);
  quiet = null;
  if (show?.state === "restored") showRestored();
  else app.link = show ?? { state: "live" };
}

function showRestored(): void {
  app.link = { state: "restored" };
  clearTimeout(restoredTimer);
  restoredTimer = setTimeout(() => {
    if (app.link.state === "restored") app.link = { state: "live" };
  }, RESTORED_MS);
}

/** True while the attached host is silent and the screen is its last known state. That
 * holds in the hour of tries and after it, when only a return to the page dials again. */
export function reconnecting(): boolean {
  return app.link.state === "reconnecting" || app.link.state === "resting";
}

/** Whether the main panel is the seat overview: a healthy host, nothing else on screen.
 * A fault or a lock shows the host's full page. A notice is a line above the overview. */
export function overviewShown(): boolean {
  const host = selectedHost();
  return (
    !!host &&
    host.id === app.attachedHostId &&
    host.status.kind === "online" &&
    !reconnecting() &&
    app.typing.allowed &&
    !host.found &&
    !app.selectedSession &&
    !app.selectedRole &&
    !app.settingsOpen &&
    !app.configurationOpen &&
    !app.linearOpen &&
    !app.notificationsOpen
  );
}

/** Brings the attached host's own panel forward, where its connection check is. */
/** Puts the Settings page in the main panel. Picking a seat, host or role closes it. */
export function openSettings(): void {
  app.settingsOpen = true;
  app.configurationOpen = false;
  app.linearOpen = false;
  app.notificationsOpen = false;
  app.logoHome = false;
}

/** Puts Configuration in the main panel. Picking a seat or host closes it. */
export function openConfiguration(): void {
  app.configurationOpen = true;
  app.notificationsOpen = false;
  app.settingsOpen = false;
  app.logoHome = false;
}

/** Puts the Linear records in the main panel. Picking a seat or host closes it. */
export function openLinear(): void {
  app.linearOpen = true;
  app.notificationsOpen = false;
  app.settingsOpen = false;
  app.configurationOpen = false;
  app.logoHome = false;
}

export function closeLinear(): void {
  app.linearOpen = false;
}

/** Puts the Notifications page in the main panel, on `note`'s row when one is named. */
export function openNotifications(note: string | null = null): void {
  app.notificationsOpen = true;
  app.notificationFocus = note;
  app.settingsOpen = false;
  app.configurationOpen = false;
  app.linearOpen = false;
  app.selectedSession = null;
  app.selectedRole = null;
  app.logoHome = false;
}

export function closeNotifications(): void {
  app.notificationsOpen = false;
  app.notificationFocus = null;
}

function linearUp(): void {
  if (linearScreen.open) closeRecord();
  else closeLinear();
}

export function closeConfiguration(): void {
  app.configurationOpen = false;
  app.linearOpen = false;
}

export function showLogo(): void {
  app.logoHome = true;
}

export function hideLogo(): void {
  app.logoHome = false;
}

export function closeSettings(): void {
  app.settingsOpen = false;
}

/** Back to the host picker, where the account panel offers sign-in. */
export function showSignIn(): void {
  app.settingsOpen = false;
  app.configurationOpen = false;
  app.linearOpen = false;
  app.notificationsOpen = false;
  app.selectedHostId = null;
  app.selectedSession = null;
  app.selectedRole = null;
}

/** Opens a seat's page in the reader, over whatever is on screen. */
export function openPage(id: string): void {
  app.pageOpen = id;
  if (app.artifacts[id]?.origin === "treehouse") notePageOpened(id);
}

/** Tells the attached daemon a person opened a page it counts, and keeps its answer. A
 * daemon that counts none, or does not keep this page, says nothing the list needs. */
function notePageOpened(page: string): void {
  app.connection?.pageViews?.opened(page).then(
    (count) => (app.pageViews = { ...app.pageViews, [page]: count }),
    () => {},
  );
}

/** Reads every count the attached daemon keeps, so the list marks pages never opened. */
export async function refreshPageViews(): Promise<void> {
  const channel = app.connection?.pageViews;
  if (!channel) return;
  try {
    app.pageViews = await channel.counts();
  } catch {
    // The marks stay as they were.
  }
}

export function closePage(): void {
  const shown = app.pageOpen ? app.artifacts[app.pageOpen] : undefined;
  if (shown) notePageClosed({ page: shown.id, title: shown.title, session: app.selectedSession });
  app.pageOpen = null;
}

export function showHost(): void {
  restoring = null;
  app.settingsOpen = false;
  app.configurationOpen = false;
  app.linearOpen = false;
  app.notificationsOpen = false;
  app.logoHome = false;
  launching = null;
  if (app.attachedHostId) storeLastOpen({ host: app.attachedHostId });
  app.selectedSession = null;
  app.selectedRole = null;
  if (app.attachedHostId) app.selectedHostId = app.attachedHostId;
}

// --- Back and Escape (COI-3904): a seat on screen is one history entry above Seats ---
// Settings, Configuration, Linear and a role are entries too (COI-6366).

interface SeatEntry {
  aterm: "seat";
  seat: string;
}

interface RouteEntry {
  aterm: "route";
  route: string;
}

function entryRoute(state: unknown): Route | null {
  const seat = seatOf(state);
  if (seat) return { kind: "seat", id: seat };
  const entry = state as Partial<RouteEntry> | null;
  return entry && entry.aterm === "route" && typeof entry.route === "string" ? parseHash(entry.route) : null;
}

/** Shows the screen a route names. False when it names a seat that is gone. */
export function applyRoute(route: Route): boolean {
  if (route.kind === "seat") {
    if (!app.sessions.some((session) => session.id === route.id)) return false;
    selectSession(route.id);
  } else if (route.kind === "role") {
    selectRole(route.slug);
  } else if (route.kind === "settings") openSettings();
  else if (route.kind === "configuration") openConfiguration();
  else if (route.kind === "notifications") openNotifications(route.note ?? null);
  else openLinear();
  return true;
}

/** The seat a history entry holds, or null. */
export function seatOf(state: unknown): string | null {
  const entry = state as Partial<SeatEntry> | null;
  return entry && entry.aterm === "seat" && typeof entry.seat === "string" ? entry.seat : null;
}

// A step back this module took itself, so its popstate is not read as a person's Back.
let ownStepBack = false;

if (typeof history !== "undefined" && typeof window !== "undefined") {
  $effect.root(() => {
    $effect(() => {
      const route = routeOf(app);
      const held = entryRoute(history.state);
      if (sameRoute(route, held)) return;
      if (route) {
        const entry: SeatEntry | RouteEntry = route.kind === "seat" ? { aterm: "seat", seat: route.id } : { aterm: "route", route: hashOf(route) };
        const url = location.pathname + location.search + hashOf(route);
        if (held) history.replaceState(entry, "", url);
        else history.pushState(entry, "", url);
      } else if (held) {
        // Left the screen some other way, so Back does not return to it.
        ownStepBack = true;
        history.back();
      }
    });
  });
  window.addEventListener("popstate", (event) => {
    if (ownStepBack) {
      ownStepBack = false;
      return;
    }
    const route = entryRoute(event.state);
    if (route && applyRoute(route)) return;
    // A seat that ended since is not returned to.
    if (route) history.replaceState(null, "", location.pathname + location.search);
    if (routeOf(app)) showHost();
  });
  // Capture, so a focused terminal never types Ctrl+Tab into the seat (COI-3946).
  window.addEventListener(
    "keydown",
    (event) => {
      const step = pageStep(event);
      if (!step || !pageSeat(step)) return;
      event.preventDefault();
      event.stopPropagation();
    },
    true,
  );
  window.addEventListener("keydown", (event) => {
    // The Mac app's Back and Forward, which a webview does not bind itself.
    if (!event.metaKey || event.shiftKey || event.altKey || event.ctrlKey) return;
    if (event.key === "[") history.back();
    else if (event.key === "]") history.forward();
    else return;
    event.preventDefault();
  });
}

/** The Seats view's rows, shared with paging so the two orders never drift (COI-3946). */
export function seatsOverview(now = Date.now()) {
  const needs = needsKaiIds();
  // A hidden role's quiet seats stay off screen. A pinned one stays, and pins lead.
  const split = splitHidden(orderSessions(app.sessions, app.roles, pinnedNow), app.hiddenRoles, (seat) => seat.state === "failed" || pinnedNow(seat) || needs.has(seat.id));
  const context = { needs, unseen: app.unseen, pinned: pinnedNow, now };
  return { needs, split, context, groups: groupSeats(split.shown, context) };
}

/** Opens the next or previous seat in the Seats view's order, and says which. */
export function pageSeat(step: 1 | -1): boolean {
  const order = seatsOverview().groups.flatMap((group) => group.seats.map((seat) => seat.id));
  const id = pageTo(order, app.selectedSession, step);
  if (!id || id === app.selectedSession) return false;
  openByPerson(id);
  const seat = app.sessions.find((session) => session.id === id);
  app.paged = `${seat?.identity ?? "Seat"}, ${order.indexOf(id) + 1} of ${order.length}`;
  return true;
}

/** From a seat to Seats, as Back does, so the history entry goes with it. */
export function backToSeats(): void {
  if (seatOf(history.state)) history.back();
  else showHost();
}

/** What takes the view on screen up one level, or null at the top (COI-3736). */
export function viewUp(): (() => void) | null {
  if (app.logoHome) return hideLogo;
  if (app.settingsOpen) return closeSettings;
  if (app.configurationOpen) return closeConfiguration;
  // A record is one level under the list, so Back reaches the list first.
  if (app.linearOpen) return linearUp;
  if (app.notificationsOpen) return closeNotifications;
  if (app.selectedSession || app.selectedRole) return backToSeats;
  return app.attachedHostId && app.selectedHostId !== app.attachedHostId ? showHost : null;
}

/** Asks the connection to dial now. A host that does not redial has nothing to hurry. */
export function retryNow(): void {
  app.connection?.retry?.();
}
const openTimers = new Map<string, ReturnType<typeof setTimeout>>();

function settleOpen(label: string): void {
  clearTimeout(openTimers.get(label));
  openTimers.delete(label);
  delete app.terminalOpening[label];
}

/** A shell that arrived after a timed-out spawn makes that refusal wrong. */
function shellArrived(label: string): void {
  settleOpen(label);
  delete app.terminalRefusals[label];
  delete app.terminalUnlock[label];
}

/** Opens a shell beside a seat. Asking again is what clears a refusal or an exit. */
export function openTerminal(sessionId: string): void {
  const channel = app.connection?.terminals;
  if (!channel || app.terminalSupport !== "yes" || app.terminalOpening[sessionId]) return;
  delete app.terminalRefusals[sessionId];
  delete app.terminalUnlock[sessionId];
  delete app.terminalUnlockNote[sessionId];
  app.terminalClosed = app.terminalClosed.filter((each) => each !== sessionId);
  storeClosed(app.terminalClosed);
  app.terminals = app.terminals.filter((entry) => !(entry.label === sessionId && entry.exit));
  app.terminalOpening[sessionId] = true;
  openTimers.set(
    sessionId,
    setTimeout(() => {
      settleOpen(sessionId);
      app.terminalRefusals[sessionId] = NO_ANSWER;
    }, OPEN_TIMEOUT_MS),
  );
  channel.open(sessionId);
}

/** Asserts the passkey, which opens the daemon's remote-shell window, then asks again. */
export async function unlockTerminal(sessionId: string): Promise<void> {
  const passkey = app.connection?.passkey;
  if (!passkey || app.terminalUnlock[sessionId] !== "ready") return;
  app.terminalUnlock[sessionId] = "asking";
  delete app.terminalUnlockNote[sessionId];
  try {
    await passkey.assert();
    openTerminal(sessionId);
  } catch (error) {
    app.terminalUnlock[sessionId] = "ready";
    app.terminalUnlockNote[sessionId] = error instanceof Error ? error.message : String(error);
  }
}

/** Ends a seat's shell, or dismisses one that already ended, and keeps it closed. */
export function closeTerminal(sessionId: string): void {
  const entry = terminalFor(app.terminals, sessionId);
  if (!entry) return;
  dismissed.add(entry.id);
  if (entry.exit) app.terminals = app.terminals.filter((each) => each.id !== entry.id);
  else app.connection?.terminals?.close(entry.id);
  app.terminalClosed = [...app.terminalClosed.filter((each) => each !== sessionId), sessionId];
  storeClosed(app.terminalClosed);
}

export async function checkHost(host: Host): Promise<void> {
  // The broker's list is a brokered host's only probe.
  if (host.kind !== "daemon" || host.brokered) return;
  host.status = { kind: "checking" };
  const kind = (seen: MachineKind | undefined) => (host.machineKind = seen);
  const weight = (seen: number | undefined) => (host.placement = seen);
  const limit = (seen: number | undefined) => (host.seatLimit = seen);
  const daemon = (id: string | undefined, node: HostNode | undefined) => {
    host.daemonId = id;
    host.node = node;
  };
  const seats = (seen: Session[]) => {
    host.seats = seen;
  };
  // Both paths at once, the daemon's own listener preferred, since same-LAN drops were
  // cut in Serve (COI-3981). A slow link waits on neither (COI-4031, COI-4033).
  const direct = directCandidate(host.address);
  try {
    const serve = probe(host.address, undefined, kind, weight, limit, daemon, seats);
    const picked = direct ? await pickPath(probe(direct, undefined, kind, weight, limit, daemon, seats), serve, DIRECT_GRACE_MS) : { path: "serve" as const, value: await serve };
    host.dial = picked.path === "direct" && direct ? direct : undefined;
    host.status = { kind: "online", sessionCount: picked.value };
    host.answered = true;
  } catch {
    // The socket failure says nothing, so ask over HTTPS which layer stopped it.
    const { layer, message } = await diagnose(host.address);
    host.status = { kind: "unreachable", reason: message, layer };
    host.seats = undefined;
    watchHost(host);
    return;
  }
  stopWatching(host);
  // Picked while the probe was still out, so attach now that it answered.
  if (app.selectedHostId === host.id && app.attachedHostId !== host.id) selectHost(host);
  if (!host.found) void refreshFound();
}

// Hosts that are not answering are asked again on the backoff and on every return to
// the page, so they never wait for a tap (COI-3352). Keyed by address: ids change.
const rechecks = new Map<string, Recheck>();
const downNotes = new Map<string, () => void>();

function watchHost(host: Host): void {
  if (host.kind !== "daemon") return;
  let recheck = rechecks.get(host.address);
  if (!recheck) {
    recheck = new Recheck(() => recheckHost(host));
    rechecks.set(host.address, recheck);
    // The row's words, from here until it is no longer watched (COI-3996).
    const refused = host.status.kind === "unreachable" && host.status.layer && host.status.layer !== "network";
    downNotes.set(host.address, recordShown(refused ? "host refused" : "host not answering", host.address));
  }
  recheck.start();
}

function stopWatching(host: Host): void {
  rechecks.get(host.address)?.stop();
  rechecks.delete(host.address);
  downNotes.get(host.address)?.();
  downNotes.delete(host.address);
}

/** The checkHost probe without its Checking screen, so the page does not flicker.
 * Attaches the host if it was the one picked. */
async function recheckHost(host: Host): Promise<boolean> {
  try {
    host.status = { kind: "online", sessionCount: await probe(host.address, undefined, (kind) => (host.machineKind = kind), (weight) => (host.placement = weight), (limit) => (host.seatLimit = limit), (id, node) => {
      host.daemonId = id;
      host.node = node;
    }, (seen) => {
      host.seats = seen;
    }) };
  } catch {
    return false;
  }
  host.answered = true;
  stopWatching(host);
  if (app.selectedHostId === host.id && app.attachedHostId !== host.id) selectHost(host);
  if (!host.found) void refreshFound();
  return true;
}

// A host not attached is counted by its probe, which goes stale as seats start and end,
// so each one is asked again while the page is open (COI-4112, discovery.md).
const COUNT_REFRESH_MS = 15_000;
let counting = false;

if (typeof window !== "undefined" && typeof document !== "undefined") {
  const wake = () => {
    if (document.visibilityState === "visible") for (const recheck of rechecks.values()) recheck.wake();
    void refreshCounts();
  };
  window.addEventListener("online", wake);
  window.addEventListener("focus", wake);
  document.addEventListener("visibilitychange", wake);
  setInterval(() => void refreshCounts(), COUNT_REFRESH_MS);
}

const FOUND_REFRESH_MS = 60_000;
let refreshingFound = false;
let refreshFoundAgain = false;

/** Re-asks each online daemon host, lists new ones, prunes. Why: discovery.md. */
async function refreshFound(): Promise<void> {
  if (refreshingFound) {
    refreshFoundAgain = true;
    return;
  }
  refreshingFound = true;
  try {
    do {
      refreshFoundAgain = false;
      // The silent attached host reads online, and asking it never rests (COI-3842).
      const silent = reconnecting() ? app.attachedHostId : undefined;
      const asked = app.hosts.filter((host) => host.kind === "daemon" && !host.found && !host.brokered && host.status.kind === "online" && host.id !== silent);
      const replies = await Promise.allSettled(asked.map((host) => discover(host.address)));
      const found = replies.flatMap((reply) => (reply.status === "fulfilled" ? reply.value : []));
      if (replies.some((reply) => reply.status === "fulfilled")) {
        for (const id of staleFoundHosts(app.hosts, listedAddresses(found))) removeHost(id);
      }
      const kinds = foundKinds(found);
      for (const host of app.hosts) {
        const kind = host.brokered ? undefined : kinds.get(host.address);
        if (kind && host.id !== app.attachedHostId) host.machineKind = kind;
      }
      const added = newFoundHosts(app.hosts, found);
      insertHosts(added);
      for (const host of added) void checkHost(app.hosts.find((candidate) => candidate.id === host.id)!);
    } while (refreshFoundAgain);
  } finally {
    refreshingFound = false;
  }
}

setInterval(() => {
  if (document.visibilityState === "visible") void refreshFound();
}, FOUND_REFRESH_MS);

/** Keeps a found host on this device, as if it had been typed. */
export function saveFoundHost(host: Host): void {
  if (!host.found) return;
  const id = `saved:${host.address}`;
  if (app.selectedHostId === host.id) app.selectedHostId = id;
  if (app.attachedHostId === host.id) app.attachedHostId = id;
  host.id = id;
  host.found = false;
  persist();
}

/** Real hosts go before the dev mock row, which stays last, or at the end with none. */
function insertHosts(hosts: Host[]): void {
  const mock = app.hosts.findIndex((host) => host.kind === "mock");
  app.hosts.splice(mock < 0 ? app.hosts.length : mock, 0, ...hosts);
}

/** Adds a host by tailnet name, remembered on this device. Throws a readable message. */
export function addHost(input: string): Host {
  const saved = parseHostInput(input);
  const existing = app.hosts.find((host) => host.address === saved.address);
  if (existing) {
    saveFoundHost(existing);
    return existing;
  }
  const host = savedHost(saved);
  insertHosts([host]);
  persist();
  void checkHost(app.hosts.find((candidate) => candidate.id === host.id)!);
  return host;
}

export function removeHost(id: string): void {
  if (app.attachedHostId === id) {
    app.connection?.close();
    app.connection = null;
    app.attachedHostId = null;
  }
  const removed = app.hosts.find((host) => host.id === id);
  if (removed) stopWatching(removed);
  app.hosts = app.hosts.filter((host) => host.id !== id);
  if (app.selectedHostId === id) app.selectedHostId = null;
  persist();
}

function persist(): void {
  storeSavedHosts(app.hosts.filter((host) => host.id.startsWith("saved:")).map(({ label, address }) => ({ label, address })));
}

export function selectedHost(): Host | undefined {
  return app.hosts.find((host) => host.id === app.selectedHostId);
}

/** Selecting an online host attaches to it, so one tap reaches its seats. */
// What this device last had open, until the restore uses it or a tap overtakes it.
let restoring: LastOpen | null = loadLastOpen() ?? (BUILT_HOST ? { host: `saved:${BUILT_HOST.address}` } : null);
// A launch waiting for its seat to be listed. Any other pick by a person ends the wait.
let launching: PendingLaunch | null = null;
let restoringNow = false;
// Back from making a passkey, Settings stays open through the restore of the last host.
let reopenSettings = false;

// A host down at launch is selected too, since a recheck attaches only a selected one.
function restoreFor(host: Host): void {
  if (restoring?.host !== host.id || app.selectedHostId || host.status.kind === "checking") return;
  restoringNow = true;
  try {
    selectHost(host);
  } finally {
    restoringNow = false;
  }
  // The host comes back and the seat does not: the app rests on the overview (COI-3518).
  restoring = null;
}

export function selectHost(host: Host): void {
  if (!restoringNow) restoring = null;
  if (!(restoringNow && reopenSettings)) app.settingsOpen = false;
  app.configurationOpen = false;
  app.linearOpen = false;
  app.notificationsOpen = false;
  app.logoHome = false;
  launching = null;
  storeLastOpen({ host: host.id });
  app.selectedHostId = host.id;
  app.selectedSession = null;
  app.selectedRole = null;
  app.notice = "";
  app.openedPages = [];
  app.pageToShow = null;
  app.signingIn = {};
  if (host.status.kind !== "online" || app.attachedHostId === host.id) return;
  keepCount();
  resetAttached();
  // DEV first, so a production build folds the branch away and ships no mock.
  const connection = host.brokered ? new DaemonHost(host.address, brokeredFor(accountsClient!, brokerClient!, host.brokered.daemonId)) : import.meta.env.DEV && host.kind === "mock" ? new MockHost(undefined, terminalModeFrom(typeof location === "undefined" ? "" : location.search), deadSeatsFrom(typeof location === "undefined" ? "" : location.search), noticesFrom(typeof location === "undefined" ? "" : location.search)) : new DaemonHost(host.dial ?? host.address, undefined, host.dial ? host.address : undefined, appProofs);
  attach(host, connection);
}

/** A reply to a published page goes through any machine of the account, and the pages
 * host names none. So a reader with none attached takes one, a durable one first. */
export function attachForReply(): void {
  if (app.connection || app.selectedHostId) return;
  const coming = restoring && app.hosts.find((host) => host.id === restoring!.host);
  if (coming && coming.status.kind !== "unreachable") return;
  const online = app.hosts.filter((host) => host.kind === "daemon" && host.status.kind === "online");
  const pick = online.find((host) => host.machineKind === "durable") ?? online[0];
  if (pick) selectHost(pick);
}

/** Online machines to try for a reply, a durable one first, then the rest as listed. */
function replyMachines(): Host[] {
  const online = app.hosts.filter((host) => host.kind === "daemon" && host.status.kind === "online");
  return [...online.filter((host) => host.machineKind === "durable"), ...online.filter((host) => host.machineKind !== "durable")];
}

/** The reply, from the attached machine. One that cannot find the publisher may not be
 * linked to it, so each online machine is tried before the refusal shows. */
export async function sendPublishedReply(page: string, text: string): Promise<ReplyReceipt> {
  const tried = new Set<string | null>();
  for (;;) {
    tried.add(app.attachedHostId);
    try {
      const send = app.connection?.publishedReply;
      if (!send) throw new PageStoreRefused("offline", "The machine is not connected, so the reply was not sent.");
      return await send(page, text);
    } catch (error) {
      const lost = error instanceof PageStoreRefused && (error.reason === "no_publisher" || error.reason === "not_published_here");
      const next = lost ? replyMachines().find((host) => !tried.has(host.id)) : undefined;
      if (!next) throw error;
      selectHost(next);
      // Its welcome lists what it can do, so the reply waits for it.
      for (let waited = 0; !(app.attachedHostId === next.id && app.connection?.publishedReply); waited += 50) {
        if (waited >= REPLY_ATTACH_MS) throw error;
        await new Promise((resolve) => setTimeout(resolve, 50));
      }
    }
  }
}

const REPLY_ATTACH_MS = 8_000;

/** The reply box's Connect button: attaches each machine in turn until one can pass a
 * reply on, false when none can (COI-6366). */
export async function connectForReply(): Promise<boolean> {
  if (app.connection?.publishedReply) return true;
  if (app.connection && app.link.state !== "live") {
    retryNow();
    return true;
  }
  if (app.hosts.some((host) => host.brokered)) await refreshMachines().catch(() => {});
  await Promise.all(app.hosts.filter((host) => host.kind === "daemon" && !host.brokered && host.status.kind !== "online").map((host) => checkHost(host)));
  // The one attached already said it cannot, so it is not asked again.
  const tried = new Set<string>(app.attachedHostId && app.connection ? [app.attachedHostId] : []);
  for (;;) {
    const pick = replyMachines().find((host) => !tried.has(host.id));
    if (!pick) return false;
    tried.add(pick.id);
    if (app.attachedHostId !== pick.id) selectHost(pick);
    // Its welcome lists what it can do, so its answer waits for it.
    for (let waited = 0; waited < CONNECT_WAIT_MS; waited += 50) {
      if (app.attachedHostId === pick.id && app.connection?.publishedReply) return true;
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
  }
}

const CONNECT_WAIT_MS = 4_000;

/** Whether a machine is on its way, which the reply box's note says. */
export function replyMachineNear(): boolean {
  const picked = app.hosts.find((host) => host.id === app.selectedHostId);
  if (app.selectedHostId) return picked !== undefined && picked.status.kind !== "unreachable";
  return app.hosts.some((host) => host.kind === "daemon" && (host.status.kind === "online" || host.status.kind === "checking"));
}

/** The host being left keeps the count it last showed live (COI-4112). */
function keepCount(): void {
  const left = app.hosts.find((each) => each.id === app.attachedHostId);
  if (left?.status.kind !== "online") return;
  left.status = { kind: "online", sessionCount: splitSessions(app.sessions).running.length };
  if (sessionsIn) left.seats = app.sessions.map((seat) => ({ ...seat, identity: seat.given ?? seat.identity, given: undefined }));
}

// Long enough for a resume proof to land, so a look-away redial does not blank the list.
const HIDE_LOCKED_MS = 2500;
let hideTimer: ReturnType<typeof setTimeout> | undefined;

function hideLockedViewSoon(): void {
  clearTimeout(hideTimer);
  hideTimer = setTimeout(() => {
    if (!app.typing.allowed) hideLockedView();
  }, HIDE_LOCKED_MS);
}

/** A locked device is shown nothing (COI-5387), so what a redial kept goes. */
function hideLockedView(): void {
  app.sessions = [];
  sessionsIn = false;
  app.messages = [];
  app.asks = {};
  app.secrets = {};
  app.secretNotice = {};
  app.askOpen = {};
  app.askAt = {};
  app.artifacts = {};
  app.staged = {};
  app.stageFocus = null;
  app.pageOpen = null;
  app.pageFocus = null;
  app.media = {};
  app.mediaSeen = {};
  app.mediaFocus = {};
  app.views = {};
  app.browsers = {};
  app.terminals = [];
  app.widgets = [];
  app.notes = {};
  app.stash = {};
}

/** Drops the attached host's state, so the next screen starts clean. */
function resetAttached(): void {
  app.connection?.close();
  clearTimeout(restoredTimer);
  app.link = { state: "live" };
  app.linkDown = false;
  app.newerBuild = false;
  app.brokered = false;
  app.typing = TYPING_OPEN;
  app.passkeyAvailable = false;
  app.deviceKeyAvailable = false;
  app.resume = null;
  app.inputNotice = "";
  app.drafts = {};
  app.roles = [];
  app.sessions = [];
  sessionsIn = false;
  app.messages = [];
  app.asks = {};
  app.secrets = {};
  app.secretNotice = {};
  app.askOpen = {};
  app.askAt = {};
  app.artifacts = {};
  app.staged = {};
  app.stageFocus = null;
  app.pageOpen = null;
  app.media = {};
  app.mediaSeen = {};
  app.mediaFocus = {};
  app.pageFocus = null;
  app.views = {};
  app.browsers = {};
  app.terminals = [];
  app.terminalSupport = "unknown";
  app.webPush = false;
  app.feedbackHost = { arrived: false, has: false, version: undefined };
  app.terminalsLoaded = false;
  for (const label of Object.keys(app.terminalOpening)) settleOpen(label);
  app.terminalRefusals = {};
  app.terminalUnlock = {};
  app.terminalUnlockNote = {};
  app.machineKind = null;
  // A host without shared pins reads this device's own, and one with them replaces these.
  app.pins = loadPins();
  daemonPins = null;
  app.widgets = [];
  merging = false;
  holdsDismissals = dismissalsDue = false;
}

/** The daemon's set as it last said it, put back when a pin write is refused. */
let daemonPins: Pins | null = null;
let merging = false;

// The attached daemon holds dismissals (COI-4804), and this device's still need to go.
let holdsDismissals = false;
let dismissalsDue = false;

/** Sent on each attach, and again once a locked device may write. */
function handOverDismissals(connection: HostConnection): void {
  if (!dismissalsDue || !connection.mergeDismissals || !app.typing.allowed) return;
  dismissalsDue = false;
  const held = decisions();
  if (held.length) connection.mergeDismissals(held);
}

function shareDismissals(ids: readonly string[]): void {
  if (!holdsDismissals) return;
  const connection = app.connection;
  if (!app.typing.allowed || !connection?.dismissPage) {
    dismissalsDue = true;
    return;
  }
  for (const id of ids) connection.dismissPage(id, pageMemory.dismissed[id]?.dismissed !== false);
}

export function dismissPages(rows: Parameters<typeof dismissRows>[0]): void {
  dismissRows(rows);
  shareDismissals(rows.map((row) => row.id));
  void syncAccountDismissals(rows.map((row) => row.id));
}

export function restorePage(row: Parameters<typeof restoreRow>[0]): void {
  restoreRow(row);
  shareDismissals([row.id]);
  void syncAccountDismissals([row.id]);
}

// Accounts keeps the signed-in account's dismissals too (COI-5257), so a browser with no
// machine attached agrees with the app. A 404 means this accounts has no such route yet.
let accountDismissals = true;

/** Sends this device's decisions (or just `ids`) and takes the account's set back. */
async function syncAccountDismissals(ids?: readonly string[]): Promise<void> {
  if (!accountsClient || !accountDismissals || app.accounts.status !== "signed-in") return;
  const held = decisions();
  const send: PageDecision[] = ids ? held.filter((each) => ids.includes(each.pageId)) : held;
  try {
    takeDismissals(await accountsClient.pageDismissals(send));
  } catch (error) {
    if (isSessionOver(error)) endSignIn("Your sign-in ended. Sign in again.");
    else if (error instanceof AccountsError && error.status === 404) accountDismissals = false;
  }
}

/** The daemon's pins are the pins. Its first set sends this device's own, once. */
function takePins(hostId: string, connection: HostConnection, pins: Pins): void {
  daemonPins = pins;
  app.pins = pins;
  if (!connection.mergePins || mergedHosts().includes(hostId)) return;
  if (merging) {
    // The daemon's next set follows the merge, so this device's pins live there now.
    markMerged(hostId);
    merging = false;
    return;
  }
  const local = loadPins();
  if (local.pinned.length === 0 && local.unpinned.length === 0) return markMerged(hostId);
  merging = true;
  connection.mergePins(local);
}

function attach(host: Host, connection: HostConnection): void {
  if (quiet) clearTimeout(quiet.timer);
  quiet = null;
  app.connection = connection;
  app.brokered = (connection as HostConnection).brokered === true;
  app.attachedHostId = host.id;
  connection.subscribe((event) => {
    // The roster's colour per role is not drawn. Every seat gets one mark (COI-3621).
    if (event.type === "roster") {
      app.roles = event.roles.map((role) => ({ ...role, color: SEAT_MARK }));
      app.knownRoles = app.roles;
      storeKnownRoles(app.roles);
    }
    else if (event.type === "sessions") {
      app.unseen = nextUnseen(app.sessions, event.sessions, viewingSession(), app.unseen);
      app.sessions = nameSeats(event.sessions);
      sessionsIn = true;
      const arrived = launching ? newSeatFor(launching, event.sessions, Date.now()) : null;
      if (arrived) {
        // Listed before or after `launched`, so a start still in flight counts too.
        const placed = app.placement?.state !== "failed" && app.placement?.hostId === host.id && app.placement.role === launching?.role;
        selectSession(arrived);
        if (placed && app.placement) app.placement.session = arrived;
      }
      // The list is in, so a launch here can tell its new seat from the ones already up.
      if (placing?.hostId === host.id && !placing.sent) launchPlaced(connection);
    }
    else if (event.type === "message") app.messages = upsertMessage(app.messages, event.message);
    else if (event.type === "typing") {
      app.typing = event.typing;
      if (event.typing.allowed) {
        app.resume = null;
        clearTimeout(hideTimer);
      }
      else {
        // A refused kept key is dropped, which offers the sign-in that types.
        if (accountsClient) app.accounts.restored = accountsClient.readOnly;
        if (event.typing.reason === "passkey_required") hideLockedViewSoon();
      }
      handOverDismissals(connection);
    }
    else if (event.type === "resume") {
      app.resume = event.state;
      // A refused proof is a lock Kai has to lift, so the redial shows as it always did.
      if (quiet?.redialed && event.state !== "resuming") endQuiet(event.state === "ended" ? { state: "restored" } : null);
    }
    else if (event.type === "notice") app.notice = event.text;
    else if (event.type === "open_url") offerPage(event.session, event.url);
    else if (event.type === "staged") stageLine(event.label, { terminal: event.session, body: event.body, text: event.text });
    else if (event.type === "notify") {
      // Every ping is listed on the Notifications page, read or not (COI-6416).
      recordPush(event.notify, host.id);
      // A quiet ping is FYI the daemon pushed nowhere: no chime, notice or waiting row.
      if (!event.notify.quiet) {
        // A replay is a notice held while no client was here, so it only lists.
        if (!event.replay) app.notify = event.notify;
        // A notify is sent once and the slot holds the latest, so keep it until opened or
        // cleared (COI-6385). A ping from the seat on screen is read there, so not kept.
        if (event.notify.page || openSeat() !== event.notify.session) recordNotice(event.notify, host.id, event.kept === true);
        else if (event.kept) noticeRead(event.notify, host.id);
      }
    }
    // The daemon keeps notices, so tell it what was put away while it was out of reach.
    else if (event.type === "notify_log") recordLog(event.pings, event.seen, host.id);
    else if (event.type === "notice_log") for (const id of pendingSeen(host.id)) app.connection?.markNoticeSeen?.(id);
    else if (event.type === "notice_seen") {
      noticesHeld(host.id, event.unseen);
      heardSeen(host.id, event.unseen);
    }
    else if (event.type === "input_refused") app.inputNotice = event.text;
    else if (event.type === "input_locked") app.inputLockedAt[event.session] = Date.now();
    else if (event.type === "input_unconfirmed") {
      markDropped(cacheKey(host.id, event.session), event.since);
      resend(cacheKey(host.id, event.session), event.since);
    }
    else if (event.type === "composed") noteReceipt(cacheKey(host.id, event.session), event.sendId, { state: event.state, ...(event.reason ? { reason: event.reason } : {}) });
    else if (event.type === "compose_lost") markLost(cacheKey(host.id, event.session), event.sendId);
    else if (event.type === "pins") takePins(host.id, connection, event.pins);
    else if (event.type === "pins_merge_refused") merging = false;
    else if (event.type === "widgets") {
      app.widgets = event.widgets;
      void syncHomeWidgets(host.id, event.widgets, connection.widgetsUrl);
    }
    else if (event.type === "widget_refused") app.notice = event.text;
    else if (event.type === "pin_refused") {
      // A seat pins from inside itself, so the refusal is said there when one is open.
      if (app.selectedSession) app.inputNotice = event.text;
      else app.notice = event.text;
      if (daemonPins) app.pins = daemonPins;
    }
    else if (event.type === "ask") {
      app.asks[event.ask.id] = event.ask;
      app.askAt[event.ask.id] ??= Date.now();
      // The next question of a call she is answering stays in the card she is in.
      if ((event.ask.position ?? 1) > 1 && Date.now() - (continuing.get(event.ask.session) ?? 0) < CONTINUE_MS) app.askOpen[event.ask.id] = true;
    } else if (event.type === "asked") finishAsk(event);
    else if (event.type === "artifact") {
      app.artifacts[event.artifact.id] = event.artifact;
      noteSeatEnded(event.artifact.id, event.artifact.seatEnded);
    }
    else if (event.type === "page_dismissals") takeDismissals(event.dismissals, event.own);
    else if (event.type === "page_dismissals_refused") dismissalsDue = true;
    else if (event.type === "notes") {
      app.notes[host.id] = event.notes;
      app.noteNotice = "";
    }
    else if (event.type === "note_refused") app.noteNotice = event.text;
    else if (event.type === "secret_ask") app.secrets[event.ask.id] = event.ask;
    else if (event.type === "secret_settled") {
      delete app.secrets[event.id];
      delete app.secretNotice[event.id];
    } else if (event.type === "secret_refused") app.secretNotice[event.id] = event.text;
    else if (event.type === "drafts") {
      app.stash[host.id] = event.drafts;
      app.stashNotice = "";
    }
    else if (event.type === "draft_refused") app.stashNotice = event.text;
    else if (event.type === "artifact_update") {
      const page = app.artifacts[event.id];
      if (page) Object.assign(page, { waiting: event.waiting ?? page.waiting, seatEnded: event.seatEnded ?? page.seatEnded, endedAt: event.endedAt ?? page.endedAt });
      if (event.seatEnded !== undefined) noteSeatEnded(event.id, event.seatEnded);
    }
    else if (event.type === "page_store_changed") {
      const page = app.artifacts[event.id];
      if (page) page.storeRev = Math.max(page.storeRev ?? 0, event.rev);
    }
    else if (event.type === "artifact_closed") {
      delete app.artifacts[event.id];
      if (app.pageFocus?.id === event.id) app.pageFocus = null;
    } else if (event.type === "artifact_focus") {
      if (app.artifacts[event.id]) app.pageFocus = { id: event.id, session: event.session, n: ++nextPageFocus };
    }
    else if (event.type === "media") {
      app.media[event.item.session] = addToShelf(app.media[event.item.session] ?? [], event.item);
      if (event.focus) focusMedia(event.item.session, event.item.id);
    } else if (event.type === "media_focus") focusMedia(event.session, event.id);
    else if (event.type === "media_closed") app.media[event.session] = removeFromShelf(app.media[event.session] ?? [], event.id);
    else if (event.type === "view") app.views[event.view.id] = event.view;
    else if (event.type === "view_update") {
      const view = app.views[event.id];
      if (view) Object.assign(view, { toolResult: event.toolResult ?? view.toolResult, cancelled: event.cancelled ?? view.cancelled });
    }
    else if (event.type === "view_closed") delete app.views[event.id];
    else if (event.type === "browser") app.browsers[event.browser.session] = event.browser;
    else if (event.type === "passkey") app.passkeyAvailable = event.available;
    else if (event.type === "device_key") app.deviceKeyAvailable = event.available && bridge() !== null;
    else if (event.type === "machine_kind") {
      app.machineKind = event.kind;
      const row = app.hosts.find((candidate) => candidate.id === app.attachedHostId);
      if (row && event.kind) row.machineKind = event.kind;
    }
    else if (event.type === "node") {
      const row = app.hosts.find((candidate) => candidate.id === app.attachedHostId);
      if (row) row.node = event.node;
    }
    else if (event.type === "features") {
      app.terminalSupport = event.terminals ? "yes" : "no";
      app.webPush = event.webPush === true;
      app.welcomes += 1;
      app.feedbackHost = { arrived: true, has: event.feedback === true, version: event.daemonVersion };
      holdsDismissals = dismissalsDue = event.pageDismissals === true;
      // A daemon rolled back below `notes` sends no set to replace the last one.
      if (event.notes !== true) delete app.notes[host.id];
      handOverDismissals(connection);
    }
    else if (event.type === "terminals") {
      app.terminals = applyList(app.terminals, event.terminals, app.terminalSeats, dismissed);
      app.terminalsLoaded = true;
      for (const each of app.terminals) if (each.label && !each.exit) shellArrived(each.label);
    }
    else if (event.type === "terminal_opened") {
      app.terminalSeats[event.id] = event.label;
      storeSeats(app.terminalSeats);
      app.terminals = claim(app.terminals, event.id, event.label);
      // The reply can beat the list, so opening ends when the list shows the shell.
      if (app.terminals.some((entry) => entry.id === event.id)) shellArrived(event.label);
    }
    else if (event.type === "terminal_exit") app.terminals = recordExit(app.terminals, event.id, event.code);
    else if (event.type === "terminal_refused") {
      settleOpen(event.label);
      app.terminalRefusals[event.label] = event.text;
      if (event.unlock) app.terminalUnlock[event.label] = "ready";
    }
    else if (event.type === "seat_closed") {
      const gone = closePending;
      closePending = null;
      if (gone?.id === event.session) {
        const canReopen = app.connection?.canReopen === true;
        app.closeNote = closedWords(gone.identity, gone.roleName, canReopen);
        app.closeAction = canReopen ? { kind: "reopen", session: gone.id, ref: gone.ref } : null;
        if (app.selectedSession === gone.id) showHost();
      }
    }
    else if (event.type === "seat_close_refused") {
      app.closeNote = event.text;
      // Work on no remote is the person's call: close again, forced, after a second ask.
      app.closeAction = event.unpushed && closePending ? { kind: "force", session: closePending.id, ref: closePending.ref } : null;
      if (!event.unpushed) closePending = null;
    }
    else if (event.type === "seat_reopened") {
      app.closeNote = "Reopened. It opens here once the host lists it.";
      app.closeAction = null;
      // A fresh name, so it is found as a launch is: the first new seat of its role.
      launching = beginLaunch(event.role, app.sessions, Date.now());
    }
    else if (event.type === "seat_reload") app.reloads[event.session] = { state: event.state, text: event.text };
    else if (event.type === "notice_dismissed") delete app.noticeDismissing[noticeKey(event.session, event.notice)];
    else if (event.type === "notice_dismiss_refused") {
      delete app.noticeDismissing[noticeKey(event.session, event.notice)];
      app.noticeRefusal[event.session] = event.text;
    }
    else if (event.type === "seat_reopen_refused") {
      app.closeNote = event.text;
      app.closeAction = null;
    }
    else if (event.type === "launch") {
      if (placing?.hostId === host.id && placing.sent && placing.role === event.role && event.state !== "starting") placementAnswered(host, event.state === "started", event.text);
      app.launches[event.role] = { state: event.state, text: event.text };
      // Watch from the tap: the seat can be listed before `launched`, or after it.
      if (event.state === "failed") launching = null;
      else if (event.state === "starting" || launching?.role !== event.role) launching = beginLaunch(event.role, app.sessions, Date.now());
    }
    else if (event.type === "reconnecting") {
      app.linkDown = true;
      const link: Link = { state: "reconnecting", attempt: event.attempt, retryAt: event.retryAt };
      if (quiet) quiet.held = link;
      else if (app.link.state === "live" || app.link.state === "restored") {
        // The window ends showing whatever the redial has come to by then.
        quiet = { timer: setTimeout(() => endQuiet(quiet?.held ?? null), QUIET_REDIAL_MS), held: link, redialed: false };
      } else app.link = link;
    }
    else if (event.type === "resting") {
      if (quiet) endQuiet({ state: "resting" });
      else app.link = { state: "resting" };
    }
    else if (event.type === "reconnected") {
      app.linkDown = false;
      app.resume = null;
      // The new connection re-sends pending asks. The old ones belong to a dead daemon.
      app.asks = {};
      app.secrets = {};
      app.secretNotice = {};
  app.secrets = {};
  app.secretNotice = {};
      app.askOpen = {};
      app.askAt = {};
  app.askOpen = {};
  app.askAt = {};
      app.artifacts = {};
      app.pageOpen = null;
      // The daemon replays each shelf on the new connection.
      app.media = {};
      if (quiet) {
        // Back inside the window. A held proof decides, else it came back whole.
        quiet.held = { state: "restored" };
        quiet.redialed = true;
        queueMicrotask(() => {
          if (quiet?.redialed && app.resume !== "resuming") endQuiet(null);
        });
      } else showRestored();
      // A hosted page is not served by the daemon, so a reload brings no new build.
      if (event.newerBuild && !EXTERNAL) app.newerBuild = true;
    }
    else if (event.type === "closed") {
      clearTimeout(restoredTimer);
      if (quiet) clearTimeout(quiet.timer);
      quiet = null;
      launching = null;
      app.link = { state: "live" };
      host.status = { kind: "unreachable", reason: event.reason };
      host.seats = undefined;
      watchHost(host);
      app.attachedHostId = null;
      app.connection = null;
      app.selectedSession = null;
      app.selectedRole = null;
      // The close may be the sign-in or the machine, so ask now and not in half a minute.
      if (host.brokered) void refreshBrokered();
    }
  });
}

export function selectSession(id: string): void {
  if (!restoringNow) restoring = null;
  if (!(restoringNow && reopenSettings)) app.settingsOpen = false;
  app.configurationOpen = false;
  app.linearOpen = false;
  app.notificationsOpen = false;
  app.logoHome = false;
  app.closing = null;
  launching = null;
  app.selectedSession = id;
  app.selectedRole = null;
  delete app.unseen[id];
}

/** A seat on another machine: attach there, then open it. */
export function openSeatOn(host: Host, id: string): void {
  selectHost(host);
  openByPerson(id);
}

/** Pinned by the person, or by the role's default when they never decided. */
export function pinnedNow(session: Session): boolean {
  return isPinned(session.id, app.pins, app.roles.find((role) => role.slug === session.role)?.pinnedByDefault === true);
}

export function togglePinned(session: Session): void {
  const was = pinnedNow(session);
  app.pins = flipPin(session.id, was, app.pins);
  // Shown at once, and the daemon's answer replaces it for every client (COI-3917).
  if (app.connection?.sharedPins && app.connection.setPin) app.connection.setPin(session.id, !was);
  else storePins(app.pins);
}

/** On shows a role's seats and off takes its quiet seats out of the list. */
export function setRoleShown(role: string, shown: boolean): void {
  if (shown === !app.hiddenRoles.includes(role)) return;
  app.hiddenRoles = flipHidden(role, app.hiddenRoles);
  storeHidden(app.hiddenRoles);
}

export function showAllRoles(): void {
  app.hiddenRoles = [];
  storeHidden(app.hiddenRoles);
}

let closePending: { id: string; ref: string; identity: string; role: string; roleName: string } | null = null;

/** Seats a card or a waiting page concerns, as one set so a row costs a lookup. */
export function needsKaiIds(): Set<string> {
  return new Set([...waitingSeats().map((seat) => seat.sessionId), ...Object.values(app.asks).map((ask) => ask.session)]);
}

/** Whether to offer Close. A read-only or redialing connection offers none. */
export function closable(session: Session, needsKai: boolean): boolean {
  if (!app.connection?.closeSeat || !app.typing.allowed || reconnecting()) return false;
  return fullyIdle(session, { needsKai, unseen: !!app.unseen[session.id] });
}

/** Whether a seat offers Duplicate at all: a running seat on a host that can launch. */
export function duplicable(session: Session): boolean {
  return !!app.connection?.canLaunch && session.state !== "failed";
}

/** Why Duplicate is held, in the words the button carries. Null when it can start one.
 * The same rules as a launch: one in flight, typing not allowed, a redial under way. */
export function duplicateHeld(session: Session): string | null {
  if (app.launches[session.role]?.state === "starting" || app.placement?.state === "placing") return "Another seat is starting.";
  if (!app.typing.allowed) return "Read only.";
  if (reconnecting()) return "Reconnecting.";
  return null;
}

/** Why Retry is held on a failed launch, in the words it carries, or null (COI-6296). */
export function retryHeld(session: Session): string | null {
  if (app.launches[session.role]?.state === "starting") return "Retrying.";
  return duplicateHeld(session);
}

/** Runs the failed launch again: the same `launch` call Duplicate and Launch use. */
export function retryLaunch(session: Session): void {
  if (session.state !== "failed" || !app.connection?.canLaunch || retryHeld(session)) return;
  app.connection.launch(session.role, session.seat);
}

/** Asks an unreachable host again, and says what came of it. */
export async function retryHost(host: Host): Promise<void> {
  await checkHost(host);
  app.notice = host.status.kind === "online" ? `${host.label} answered.` : `${host.label} still did not answer.`;
}

/** Starts a fresh seat of the same role and harness on the attached host. */
export function duplicateSeatNow(session: Session): void {
  if (!duplicable(session) || duplicateHeld(session)) return;
  app.connection?.launch(session.role, session.seat);
}

/** Closes the seat the person confirmed, by its ref and never its name. */
export function closeSeatNow(session: Session): void {
  app.closing = null;
  if (!session.ref || !app.connection?.closeSeat) return;
  closePending = { id: session.id, ref: session.ref, identity: session.identity, role: session.role, roleName: app.roles.find((role) => role.slug === session.role)?.displayName ?? session.role };
  app.closeNote = "";
  app.closeAction = null;
  app.connection.closeSeat(session.id, session.ref);
}

/** The close that was refused for unpushed work, sent again as the person's decision. */
export function closeAnyway(): void {
  const again = app.closeAction;
  app.closeAction = null;
  if (again?.kind === "force" && closePending?.id === again.session) app.connection?.closeSeat?.(again.session, again.ref, true);
}

/** Offer a reload: a daemon that answers it, a typing connection, an idle seat. */
export function reloadable(session: Session): boolean {
  if (!app.connection?.reloadSeat || !app.connection.canReload || !app.typing.allowed || reconnecting()) return false;
  return session.tui === "idle" && !!session.ref && app.reloads[session.id]?.state !== "reloading";
}

/** Offer a resume: a daemon that composes, a typing connection, a limit that is over. */
export function resumable(session: Session, now: number): boolean {
  if (!app.connection?.compose || !app.connection.canCompose || !app.typing.allowed || reconnecting()) return false;
  return !!session.limit && limitOver(session.limit, now);
}

/** Sends "continue" through compose, so a draft or a held screen holds it. */
export function resumeSeatNow(session: Session): void {
  if (!app.connection?.compose) return;
  app.resumes[session.id] = `Sent "continue" to ${session.identity}. It waits if someone is typing.`;
  app.connection.compose(session.id, "continue", [], newSendId());
}

/** Offer the resume-by-itself switch: a daemon that keeps it, a typing connection. */
export function autoResumable(): boolean {
  return !!app.connection?.setAutoResume && !!app.connection.canAutoResume && app.typing.allowed && !reconnecting();
}

export function toggleAutoResume(session: Session): void {
  app.connection?.setAutoResume?.(session.id, !session.autoResume);
}

/** Restarts the seat on its conversation, by its ref and never its name. */
export function reloadSeatNow(session: Session): void {
  if (!session.ref || !app.connection?.reloadSeat) return;
  app.reloads[session.id] = { state: "reloading", text: `Restarting ${session.identity} on its conversation, so it reads its connectors again.` };
  app.connection.reloadSeat(session.id, session.ref);
}

/** Brings back the seat just closed, under the fresh name the daemon gives it. */
export function reopenClosed(): void {
  const again = app.closeAction;
  app.closeAction = null;
  if (again?.kind === "reopen") app.connection?.reopenSeat?.(again.session, again.ref);
}

/** Closes one harness warning on a seat. The sessions push drops it (COI-4116). */
export function dismissNotice(session: string, notice: string): void {
  if (!app.connection?.dismissNotice) return;
  delete app.noticeRefusal[session];
  app.noticeDismissing[noticeKey(session, notice)] = true;
  app.connection.dismissNotice(session, notice);
}

/** Puts the note away: the seat stays open, or the closed one stays closed. */
export function dismissCloseNote(): void {
  app.closeNote = "";
  app.closeAction = null;
  closePending = null;
}

/** What the start panel says about a start with no host picked. */
export interface PlacementView {
  role: string;
  state: "placing" | "placed" | "failed";
  text: string;
  hostId?: string;
  /** The seat it opened, once listed, so the seat can name where it landed. */
  session?: string;
}

/** The attached host has listed its sessions since it attached. */
let sessionsIn = false;

/** A start in flight: the hosts left to try, and why each tried one passed. */
let placing: { role: string; seat: string; hostId: string; label: string; sent: boolean; queue: Host[]; passed: Passed[]; timer: ReturnType<typeof setTimeout> } | null = null;

/** How long one host gets to attach and answer the launch before the next is tried. */
export const PLACEMENT_TRY_MS = 20_000;

/** The roles a start offers: the attached host's roster, else the last one read here. */
export function startRoles(): Role[] {
  return app.roles.length ? app.roles : app.knownRoles;
}

/** Starts a seat of role on whichever host placement picks (COI-4101). */
export function startAnywhere(role: string, seat: string): void {
  if (placing) return;
  const plan = planPlacement(app.hosts, (host) => hostRunning(host, app.attachedHostId, app.sessions), app.attachedHostId, !reconnecting());
  placing = { role, seat, hostId: "", label: "", sent: false, queue: plan.order, passed: plan.passed, timer: setTimeout(() => {}, 0) };
  tryNextHost();
}

function tryNextHost(): void {
  if (!placing) return;
  clearTimeout(placing.timer);
  const host = placing.queue.shift();
  if (!host) {
    app.placement = { role: placing.role, state: "failed", text: placementFailure(placing.role, placing.passed) };
    placing = null;
    return;
  }
  Object.assign(placing, { hostId: host.id, label: host.label, sent: false });
  const { role } = placing;
  placing.timer = setTimeout(() => placementAnswered(host, false, `did not answer within ${PLACEMENT_TRY_MS / 1000}s`), PLACEMENT_TRY_MS);
  app.placement = { role, state: "placing", text: `Starting ${role} on ${host.label}, the host placement picked.`, hostId: host.id };
  if (app.attachedHostId === host.id && app.connection) {
    if (sessionsIn) launchPlaced(app.connection);
    return;
  }
  selectHost(host);
  // Attaching clears the pick, so the start panel stays up while the host answers.
  app.selectedRole = role;
}

function launchPlaced(connection: HostConnection): void {
  if (!placing || placing.sent) return;
  placing.sent = true;
  connection.launch(placing.role, placing.seat);
}

/** The host placing tried answered, or ran out of time: done, or on to the next. */
function placementAnswered(host: Host, started: boolean, text: string): void {
  if (!placing || placing.hostId !== host.id) return;
  clearTimeout(placing.timer);
  if (started) {
    app.placement = { role: placing.role, state: "placed", text: `Started ${placing.role} on ${host.label}.`, hostId: host.id };
    placing = null;
    return;
  }
  placing.passed.push({ host: host.label, reason: text.replace(/\.$/, "") });
  tryNextHost();
}

/** Opens a role's start panel. */
export function selectRole(slug: string): void {
  restoring = null;
  app.settingsOpen = false;
  app.configurationOpen = false;
  app.linearOpen = false;
  app.notificationsOpen = false;
  app.logoHome = false;
  launching = null;
  app.selectedRole = slug;
  app.selectedSession = null;
}

function viewingSession(): string | null {
  return app.selectedSession;
}

export function sessionById(id: string | null): Session | undefined {
  return id ? app.sessions.find((session) => session.id === id) : undefined;
}

/** A role's most recent failed launch, the one thing its start panel still reports. */
export function failedLaunchOf(slug: string): Session | undefined {
  return app.sessions.find((session) => session.role === slug && session.state === "failed");
}

export function colorOf(slug: string): string {
  return app.roles.find((role) => role.slug === slug)?.color ?? "var(--muted)";
}

/** Messages to or from one session. A target may name its role, identity, or session. */
export function messagesFor(session: Session): PeerMessage[] {
  const names = [session.role, session.given ?? session.identity, session.id];
  // A delivered message names its session, so a sibling instance does not claim it.
  const inbound = (message: PeerMessage) => (message.session ? message.session === session.id : names.includes(message.target));
  return app.messages.filter((message) => message.from.role === session.role || inbound(message));
}

for (const host of app.hosts) void checkHost(host).then(() => restoreFor(host));

/** A session's views, newest first. */
export function viewsFor(sessionId: string): View[] {
  return Object.values(app.views).filter((view) => view.session === sessionId).reverse();
}

export function asksFor(sessionId: string): Ask[] {
  return Object.values(app.asks).filter((ask) => ask.session === sessionId);
}

// One Set per roster: a row building its own made a frame cost N squared (COI-3363).
// Keyed by the array a frame replaces. A $derived recomputes when nothing watches it.
let liveCache: { list: unknown; size: number; ids: Set<string> } | null = null;
function liveIds(): Set<string> {
  const list = app.sessions;
  if (liveCache?.list !== list || liveCache.size !== list.length) liveCache = { list, size: list.length, ids: new Set(list.map((session) => session.id)) };
  return liveCache.ids;
}

/** Asks this seat's pane answers: its own, a relayed one included (COI-4420). */
export function asksOf(sessionId: string): Ask[] {
  return Object.values(app.asks).filter((ask) => ask.session === sessionId);
}

/** One ended question, with what this device knows of the pick. */
export interface AskDone {
  ask: Ask;
  outcome: AskOutcome;
  picks: number[];
  text?: string;
  at: number;
}

const KEEP_DONE = 20;
const CONTINUE_MS = 15_000;
// When a card she had open was answered, by seat, so the call's next question follows it.
const continuing = new Map<string, number>();
// What this device sent, for a host that settles without echoing the pick.
const sentHere = new Map<string, { picks: number[]; text?: string }>();

/** Answers a daemon ask. The card and the transcript's copy both come here. */
export function answerAsk(ask: Ask, picks: number[], text?: string): void {
  sentHere.set(ask.id, { picks, ...(text ? { text } : {}) });
  app.connection?.answer(ask.id, picks, text);
}

/** A question settled, here or elsewhere: it leaves, a copy stays in the transcript. */
function finishAsk(event: { id: string; outcome: AskOutcome; picks?: number[]; text?: string }): void {
  const ask = app.asks[event.id];
  const wasOpen = !!app.askOpen[event.id];
  delete app.asks[event.id];
  delete app.askOpen[event.id];
  delete app.askAt[event.id];
  const mine = sentHere.get(event.id);
  sentHere.delete(event.id);
  if (ask && event.outcome === "answered" && wasOpen) continuing.set(ask.session, Date.now());
  // The host sends two frames to the device that answered, and the second finds nothing.
  if (!ask) return;
  const picks = event.picks ?? mine?.picks ?? [];
  const text = event.text ?? mine?.text;
  app.askDone = [...app.askDone, { ask, outcome: event.outcome, picks, ...(text ? { text } : {}), at: Date.now() }].slice(-KEEP_DONE);
}

/** Questions in no card yet: in the notice stack and transcript, not over the seat. */
export const unopenedAsks = (): Ask[] => Object.values(app.asks).filter((ask) => !app.askOpen[ask.id]);

/** Workers' asks this director's pane points to, each with the seat that asked. */
export function pointersOn(sessionId: string): { ask: Ask; seat: Session }[] {
  const live = liveIds();
  return Object.values(app.asks)
    .filter((ask) => pointerSeatOf(ask, live) === sessionId)
    .flatMap((ask) => {
      const seat = app.sessions.find((session) => session.id === ask.session);
      return seat ? [{ ask, seat }] : [];
    });
}

/** The director's "Go to" tap: the asking seat, its card unfolded and focused. */
export function goToAsk(ask: Ask): void {
  app.askOpen[ask.id] = true;
  app.askShown[ask.session] = ask.id;
  cardMemo(memoKey(askScope(ask.id), choiceFromAsk(ask).options), []).collapsed = false;
  openByPerson(ask.session);
}

/** What a row says about an ask that concerns its seat, or null when none does. */
export function askLineFor(sessionId: string): string | null {
  // Almost always no ask is open, so a row costs nothing and reads no seat.
  const asks = Object.values(app.asks);
  if (asks.length === 0) return null;
  const nameOf = (id: string) => app.sessions.find((session) => session.id === id)?.identity ?? id;
  return askerLine(asks, sessionId, liveIds(), nameOf);
}

/** The oldest open ask card's title for a row's seat, or null (COI-6293). */
export function askTitleFor(sessionId: string): string | null {
  const asks = Object.values(app.asks);
  if (asks.length === 0) return null;
  const nameOf = (id: string) => app.sessions.find((session) => session.id === id)?.identity ?? id;
  return askTitle(asks, sessionId, liveIds(), nameOf, app.askAt);
}

export type Waiting = NeedsKai;

/** Seats that need you: the one list the title, badge, chip, toast and cues all read. */
export function waitingSeats(): Waiting[] {
  return seatsNeedingKai(Object.values(app.asks), Object.values(app.artifacts), app.sessions, app.openedPages);
}

let nextStage = 0;

/** A seat staged a command. The seat Kai is looking at gets its shell brought forward. */
function stageLine(seat: string, line: StagedLine): void {
  app.staged[seat] = line;
  if (seat === app.selectedSession) app.stageFocus = { seat, n: ++nextStage };
}

/** The line was run or cleared, so its note goes. */
export function clearStaged(seat: string): void {
  delete app.staged[seat];
}

let nextPage = 0;

/** A seat asked to open a page. It becomes a card, and the screen stays where it is. */
export function offerPage(sessionId: string, url: string): void {
  // The sign-in card opens this page itself, so a second card is noise (COI-3803).
  if (app.signingIn[sessionId] && isClaudeSignIn(url)) return;
  app.openedPages = offer(app.openedPages, { sessionId, url, at: Date.now() }, ++nextPage);
}

/** A seat's sign-in card came up or went. Up, it takes over its authorize page. */
export function setSigningIn(sessionId: string, up: boolean): void {
  if (!up) {
    delete app.signingIn[sessionId];
    return;
  }
  app.signingIn[sessionId] = true;
  app.openedPages = app.openedPages.filter((page) => page.sessionId !== sessionId || !isClaudeSignIn(page.url));
}

export function dismissPage(id: number): void {
  app.openedPages = app.openedPages.filter((page) => page.id !== id);
}

/** The click on a card: that seat on screen, its browser showing, the page loading. */
export function showPage(id: number): void {
  const page = app.openedPages.find((each) => each.id === id);
  if (!page) return;
  dismissPage(id);
  const seat = sessionById(page.sessionId);
  if (!seat) {
    app.notice = `That seat has ended, so ${pageLabel(page.url)} was not opened.`;
    return;
  }
  if (!app.connection?.browser) {
    app.notice = `This host does not stream a browser, so ${pageLabel(page.url)} was not opened here.`;
    return;
  }
  openByPerson(seat.id);
  app.pageToShow = { sessionId: seat.id, url: page.url, since: Date.now() };
}

/** A Waiting row opens its seat on the oldest ask, unfolded and focused (COI-6295). */
export function openWaiting(id: string): void {
  const ask = oldestAsk(asksOf(id), app.askAt);
  if (ask) goToAsk(ask);
  else openByPerson(id);
}

// A person opened this seat by click or tap, the only way one is selected.
export function openByPerson(id: string): void {
  selectSession(id);
  // Only a card she opened takes the keyboard. A question in the transcript waits.
  if (asksOf(id).some((ask) => app.askOpen[ask.id])) {
    app.focusAsk = id;
    app.focusCard++;
  }
}

/** The seat on screen, while the tab is: the one seat the cues leave alone. */
// A put-away note reaches its machine while attached, else on its next `notice_log`.
onNoticeSeen((hostId, id) => {
  if (!hostId || hostId === app.attachedHostId) app.connection?.markNoticeSeen?.(id);
});

export function openSeat(): string | null {
  return app.pageVisible ? app.selectedSession : null;
}

/** Who is waiting, for cues. A read-only browser cannot answer, so its asks sit out. */
export function cueSeats(): string[] {
  const asks = app.typing.allowed ? Object.values(app.asks) : [];
  return seatsNeedingKai(asks, Object.values(app.artifacts), app.sessions, app.openedPages).map((seat) => seat.sessionId);
}

/** Waiting seats the strong visual draws, with their role colour. */
export function glowSeats(): { sessionId: string; color: string }[] {
  const open = openSeat();
  return cueSeats()
    .filter((id) => id !== open)
    .map((sessionId) => ({ sessionId, color: colorOf(app.sessions.find((session) => session.id === sessionId)?.role ?? "") }));
}

watchBlocked((blocked) => (app.alerts.soundBlocked = app.alerts.sound && blocked));

/** Flips a cue. Turning Sound on wakes audio and plays the cue once to prove it. */
export async function setAlert(key: keyof AttentionSettings, on: boolean): Promise<void> {
  app.alerts[key] = on;
  storeAttention({ sound: app.alerts.sound, visual: app.alerts.visual });
  if (key !== "sound") return;
  if (!on) return void (app.alerts.soundBlocked = false);
  if (await unlock()) chime();
}

/** Where this page unlocks from, for the words a locked device shows. */
/** Asks the attached host to take `kind`. Resolves the words to show when it did not. */
export async function setMachineKind(kind: MachineKind): Promise<string | null> {
  const channel = app.connection?.machineKind;
  if (!channel) return "This host cannot change its kind from here.";
  try {
    app.machineKind = await channel.set(kind);
    return null;
  } catch (error) {
    // A lock already shows itself, so its words are the guard's own.
    if (error instanceof Refusal) return error.message;
    return error instanceof Error ? error.message : String(error);
  }
}

/** The account's way into the attached machine, when the connection is locked. */
export function accountPathNow(): AccountPath {
  return accountPath({
    configured: app.accounts.configured,
    brokered: app.brokered,
    locked: needsPasskey(app.typing),
    signedIn: app.accounts.status === "signed-in",
    listed: app.accounts.listed,
    hosts: app.hosts,
    attachedHostId: app.attachedHostId,
  });
}

type Through = { name: string; daemonId?: string | null; session: string | null };

function peekThrough(): Through | null {
  try {
    const kept = JSON.parse(hopStore().getItem(THROUGH_KEY) ?? "null") as (Through & { at?: number }) | null;
    if (kept && typeof kept.name === "string" && Date.now() - (kept.at ?? 0) <= HOP_WINDOW_MS) return kept;
  } catch {
    // Nothing kept, or nothing readable.
  }
  return null;
}

function dropThrough(): void {
  try {
    hopStore().removeItem(THROUGH_KEY);
  } catch {
    // Nothing kept.
  }
}

/** One press: sign in as far as it takes, then open this machine through the account. */
export async function unlockThroughAccount(): Promise<void> {
  const path = accountPathNow();
  if (path.kind !== "reopen") return;
  try {
    hopStore().setItem(THROUGH_KEY, JSON.stringify({ name: path.name, daemonId: path.daemonId, session: app.selectedSession, at: Date.now() }));
  } catch {
    // Storage can be off. A hop then lands signed in and the press is made again.
  }
  if (app.accounts.status === "signed-out") return app.accounts.hop ? signInThroughBrowser() : signIn();
  // A stored sign-in with no key reads but cannot type, so the passkey is asked first.
  if (app.accounts.restored) return signInThroughBrowser(true);
  await refreshBrokered();
}

/** After a list of machines: finishes the press, keeping the seat and what was typed. */
function followThrough(): void {
  const wanted = peekThrough();
  if (!wanted || app.accounts.status !== "signed-in" || app.accounts.restored) return;
  dropThrough();
  const machine = machineFor(app.hosts, wanted.name, wanted.daemonId ?? null);
  if (machine?.status.kind !== "online") return;
  const drafts = app.drafts;
  selectHost(machine);
  app.selectedSession = wanted.session;
  app.drafts = drafts;
}

/** Where the locked notice points: the account's button when there is one. */
export function noticePlace(): Place | "reopen" {
  return accountPathNow().kind === "reopen" ? "reopen" : placeNow();
}

export function placeNow(): Place {
  if (app.brokered) return "account";
  return app.deviceKeyAvailable ? "app-key" : PLACE;
}

/** What a seat has shared, oldest first. */
export const mediaOf = (sessionId: string): MediaItem[] => app.media[sessionId] ?? [];

export const unseenMedia = (sessionId: string): number => unseenCount(mediaOf(sessionId), app.mediaSeen[sessionId]);

let nextMediaFocus = 0;
let nextPageFocus = 0;

/** A focused page goes to its owner's panel, or the open seat once the owner ended. */
export function pageFocusFor(sessionId: string): { id: string; n: number } | null {
  const want = app.pageFocus;
  if (!want) return null;
  const ownerLive = app.sessions.some((each) => each.id === want.session);
  return want.session === sessionId || (!ownerLive && sessionId === app.selectedSession) ? want : null;
}

export function pageFocused(): void {
  app.pageFocus = null;
}

/** A seat asked to bring up one of its files. One it never shared is ignored. */
function focusMedia(sessionId: string, id: string): void {
  if (!mediaOf(sessionId).some((item) => item.id === id)) return;
  app.mediaFocus[sessionId] = { id, n: ++nextMediaFocus };
}

/** The seat's panel put the file on screen, so the ask is spent. */
export function mediaFocused(sessionId: string): void {
  delete app.mediaFocus[sessionId];
}

/** The person has looked at everything the seat has shared so far. */
export function markMediaSeen(sessionId: string): void {
  app.mediaSeen[sessionId] = mediaOf(sessionId).at(-1)?.id;
}

// --- Treehouse accounts and the broker (references/treehouse-broker.md) ---

const BROKERED_REFRESH_MS = 30_000;

/** What a person reads when accounts or the broker refuses. Both send their own words. */
export function accountsFailure(error: unknown): string {
  if (error instanceof AccountsError && error.code === "rate_limited" && error.retryAfter) return `Too many tries. Wait ${error.retryAfter} seconds and try again.`;
  return error instanceof Error ? error.message : String(error);
}

function isSessionOver(error: unknown): boolean {
  return (error as { code?: unknown } | null)?.code === "unauthorized";
}

// Accounts' names win over the broker's, which lag a rename by up to an hour.
// The epoch keeps a list read before a rename from restoring the old name.
const accountNames = new Map<string, string>();
let namesEpoch = 0;

const nameOf = (daemon: BrokerDaemon): string => accountNames.get(daemon.id) ?? daemon.name;

function brokerHost(daemon: BrokerDaemon): Host {
  return {
    id: `${BROKER_PREFIX}${daemon.id}`,
    label: nameOf(daemon),
    address: "through the broker",
    kind: "daemon",
    brokered: { daemonId: daemon.id, substrate: daemon.substrate },
    status: brokerStatus(daemon),
    ...(daemon.machineKind ? { machineKind: daemon.machineKind } : {}),
  };
}

function brokerStatus(daemon: BrokerDaemon): Host["status"] {
  return daemon.state === "online" ? { kind: "online", sessionCount: null } : { kind: "unreachable", reason: "Offline. It is not connected to the broker." };
}

/** Lists the account's machines, online first. The attached one keeps its own state. */
function applyBrokered(daemons: readonly BrokerDaemon[]): void {
  const have = new Map(app.hosts.filter((host) => host.brokered).map((host) => [host.id, host]));
  const ordered = [...daemons].sort((a, b) => Number(b.state === "online") - Number(a.state === "online"));
  const rows = ordered.map((daemon) => {
    const row = have.get(`${BROKER_PREFIX}${daemon.id}`);
    if (!row) return brokerHost(daemon);
    row.label = nameOf(daemon);
    if (row.id !== app.attachedHostId) {
      row.status = brokerStatus(daemon);
      if (row.status.kind !== "online") row.seats = undefined;
      if (daemon.machineKind) row.machineKind = daemon.machineKind;
    }
    return row;
  });
  const others = app.hosts.filter((host) => !host.brokered);
  const mock = others.filter((host) => host.kind === "mock");
  app.hosts = [...others.filter((host) => host.kind !== "mock"), ...rows, ...mock];
  if (app.selectedHostId?.startsWith(BROKER_PREFIX) && !rows.some((row) => row.id === app.selectedHostId)) app.selectedHostId = null;
}

/** The machines again. A failure keeps the last list. A refused session ends sign-in. */
async function refreshBrokered(): Promise<void> {
  if (!brokerClient || app.accounts.status !== "signed-in") return;
  void refreshHostedPageList();
  const epoch = namesEpoch;
  // A failed read of accounts' names keeps the last ones, else the broker's.
  const named = accountsClient!.daemons().catch(() => null);
  try {
    const daemons = await brokerClient.daemons();
    const owned = await named;
    if (owned && epoch === namesEpoch) {
      accountNames.clear();
      for (const each of owned) accountNames.set(each.id, each.name);
    }
    applyBrokered(daemons);
    app.accounts.listed = true;
    app.accounts.listError = "";
    followThrough();
    void listBrokeredSeats();
  } catch (error) {
    if (isSessionOver(error)) endSignIn("Your sign-in ended. Sign in again.");
    else app.accounts.listError = accountsFailure(error);
  }
}

let listingSeats = false;

/** One ticket and one list per broker-only machine, on the machine list's own clock.
 * Each ticket is unlocked by the session first. Only `byPerson` may run a passkey. */
async function listBrokeredSeats(byPerson = false): Promise<void> {
  if (listingSeats || !brokerClient) return;
  listingSeats = true;
  const rows = machineRows(app.hosts, app.attachedHostId, app.selectedHostId);
  try {
    // One at a time: the broker caps how many tickets sit unused.
    for (const host of brokeredToAsk(rows, app.attachedHostId)) {
      // A kept sign-in has no ceremony, so the clock's ask would be refused again.
      if (host.seatsLocked && app.accounts.restored && !byPerson) continue;
      const via = brokeredFor(accountsClient!, brokerClient!, host.brokered!.daemonId);
      try {
        host.seats = await listSeats(await via.dial(), undefined, (node) => (host.node = node), byPerson ? via.unlock : (id, nonce) => accountsClient!.unlockBySession(id, nonce).then((grant) => grant.token));
        host.seatsFailed = false;
        host.seatsLocked = false;
      } catch (error) {
        // Old rows would read as live, so they go and the group says why.
        host.seats = undefined;
        host.seatsLocked = error instanceof Refusal;
        host.seatsFailed = !host.seatsLocked;
      }
    }
  } finally {
    listingSeats = false;
  }
}

/** The Unlock under a locked machine: sign in again if kept, else ask with a passkey. */
export function unlockSeatList(): void {
  if (app.accounts.restored) void signInThroughBrowser(true);
  else void listBrokeredSeats(true);
}

/** Nothing of the account stays: not its machines, nor a brokered connection. */
function endSignIn(message: string): void {
  if (app.attachedHostId?.startsWith(BROKER_PREFIX)) {
    resetAttached();
    app.connection = null;
    app.attachedHostId = null;
    app.selectedSession = null;
    app.selectedRole = null;
  }
  app.hosts = app.hosts.filter((host) => !host.brokered);
  dropThrough();
  accountNames.clear();
  namesEpoch++;
  if (app.selectedHostId?.startsWith(BROKER_PREFIX)) app.selectedHostId = null;
  pagesClient?.forget();
  Object.assign(app.hostedPages, { list: [], listed: false, listError: "", open: null, opening: "", openError: "" });
  Object.assign(app.hostedPages.requests, { list: [], busy: "", error: "" });
  resetPageShare();
  forgetPageRef();
  Object.assign(app.accounts, { status: "signed-out", name: "", error: message, listed: false, listError: "", restored: false });
}

async function startSignIn(run: () => Promise<{ name: string }>): Promise<void> {
  if (!accountsClient || app.accounts.status !== "signed-out") return;
  app.accounts.status = "signing-in";
  app.accounts.error = "";
  try {
    const session = await run();
    Object.assign(app.accounts, { status: "signed-in", name: session.name, restored: false });
  } catch (error) {
    dropThrough();
    Object.assign(app.accounts, { status: "signed-out", error: accountsFailure(error) });
    return;
  }
  accountDismissals = true;
  void syncAccountDismissals();
  await refreshBrokered();
}

// --- The sign-in hop: accounts' own page signs in (references/system-browser.md) ---

const HANDOFF_KEY = "treehouse.handoff.v1";
const NO_BROWSER = "This app cannot open the sign-in page in your browser yet.";
// Past this the hop is given up on, and a kept verifier for a killed app is dropped.
const HOP_WINDOW_MS = 10 * 60_000;
// The page is told only `add`. `code` is this client's own: show the code on return.
type Hop = { verifier: string; state: string; intent?: "add" | "code" };
let pending: Hop | null = null;
let stopListening: (() => void) | null = null;
let hopTimer: ReturnType<typeof setTimeout> | null = null;

// A page keeps its verifier in session storage and an app in local storage, so a killed
// app can trade its return. It trades nothing without the code, and it expires.
const hopStore = (): Storage => (IN_APP ? localStorage : sessionStorage);

function keepPending(hop: Hop): void {
  try {
    hopStore().setItem(HANDOFF_KEY, JSON.stringify({ ...hop, at: Date.now() }));
  } catch {
    // Storage can be off. The hop then cannot come back, and the exchange says so.
  }
}

function peekPending(): Hop | null {
  try {
    const kept = JSON.parse(hopStore().getItem(HANDOFF_KEY) ?? "null") as (Hop & { at?: number }) | null;
    if (kept && typeof kept.verifier === "string" && typeof kept.state === "string" && Date.now() - (kept.at ?? 0) <= HOP_WINDOW_MS) {
      return { verifier: kept.verifier, state: kept.state, ...(kept.intent === "add" || kept.intent === "code" ? { intent: kept.intent } : {}) };
    }
  } catch {
    // Nothing kept, or nothing readable.
  }
  return null;
}

function takePending(): Hop | null {
  const held = pending;
  pending = null;
  stopListening?.();
  stopListening = null;
  app.accounts.openedIn = null;
  if (hopTimer) clearTimeout(hopTimer);
  hopTimer = null;
  const stored = peekPending();
  try {
    hopStore().removeItem(HANDOFF_KEY);
  } catch {
    // Nothing kept.
  }
  return held ?? stored;
}

/** Waits on the browser: a return finishes, a dismissal or the time limit gives up. */
function listen(browser: SystemBrowser): void {
  const stopReturn = browser.onReturn((url) => void finishHandoff(url));
  const stopClosed = browser.onClosed(() => cancelSignIn());
  // A window on another desktop is said, so the sign-in never looks broken (COI-5731).
  const stopShown = browser.onShown(({ app: name, onscreen }) => {
    if (!onscreen) app.accounts.openedIn = { app: name, at: Date.now() };
  });
  stopListening = () => {
    stopShown();
    stopReturn();
    stopClosed();
  };
  hopTimer = setTimeout(() => {
    if (app.accounts.status !== "signing-in") return;
    takePending();
    Object.assign(app.accounts, { status: "signed-out", error: "The sign-in took too long. Try again." });
  }, HOP_WINDOW_MS);
}

/** From accounts' page: check the return is ours, trade the code, list the machines. */
async function finishHandoff(returnUrl: string): Promise<void> {
  const hop = takePending();
  if (!accountsClient) return;
  try {
    if (!hop) throw new HandoffError("The sign-in did not come back as expected, so nothing was signed in. Try again.");
    const session = await accountsClient.handoff(readReturn(returnUrl, hop.state), hop.verifier);
    Object.assign(app.accounts, { status: "signed-in", name: session.name, error: "", restored: false });
    // Back from making a passkey: the list is the truth, so only the place is restored.
    if (hop.intent === "add" || hop.intent === "code") {
      app.accounts.backFromAdd = true;
      reopenSettings = true;
      openSettings();
    }
  } catch (error) {
    // A second sign-in that fails leaves the one already held.
    dropThrough();
    Object.assign(app.accounts, { status: accountsClient.session ? "signed-in" : "signed-out", error: accountsFailure(error) });
    return;
  }
  if (app.brokered && !app.typing.allowed) unlockAgain();
  accountDismissals = true;
  void syncAccountDismissals();
  await refreshBrokered();
}

/** An app's stored sign-in, taken back up at launch with nothing asked of the person. */
async function restoreSession(): Promise<void> {
  if (!accountsClient || app.accounts.status !== "signed-out") return;
  try {
    const session = await accountsClient.restore();
    if (!session || app.accounts.status !== "signed-out") return;
    Object.assign(app.accounts, { status: "signed-in", name: session.name, error: "", restored: accountsClient.readOnly });
  } catch (error) {
    if (app.accounts.status === "signed-out") app.accounts.error = isSessionOver(error) ? "Your sign-in ended. Sign in again." : accountsFailure(error);
    return;
  }
  accountDismissals = true;
  void syncAccountDismissals();
  await refreshBrokered();
}

/** Opens accounts' sign-in page: the system browser for an app, a redirect for a page. */
export async function signInThroughBrowser(again = false, intent?: "add" | "code"): Promise<void> {
  if (!treehouse || !accountsClient || !app.accounts.hop || app.accounts.status !== (again ? "signed-in" : "signed-out")) return;
  // Signing in again keeps the reading session until the new one lands.
  if (!again) app.accounts.status = "signing-in";
  app.accounts.error = "";
  try {
    const browser = IN_APP ? systemBrowser() : null;
    if (IN_APP && !browser) throw new HandoffError(NO_BROWSER);
    // The base path: accounts allows exact return addresses only.
    const hop = await startHandoff(treehouse.accountsUrl, IN_APP ? APP_RETURN : location.origin + import.meta.env.BASE_URL, intent);
    pending = { verifier: hop.verifier, state: hop.state, ...(intent ? { intent } : {}) };
    keepPending(pending);
    if (browser) {
      listen(browser);
      await browser.open(hop.url);
    } else {
      location.assign(hop.url);
    }
  } catch (error) {
    takePending();
    dropThrough();
    Object.assign(app.accounts, { status: again ? "signed-in" : "signed-out", error: accountsFailure(error) });
  }
}

/** Brings forward the browser the sign-in opened in, which switches to its desktop. */
export async function revealSignIn(): Promise<void> {
  try {
    await systemBrowser()?.reveal();
  } catch (error) {
    app.accounts.error = accountsFailure(error);
  }
}

/** The person gave up on the browser. Nothing is signed in, a late return is dropped. */
export function cancelSignIn(): void {
  if (app.accounts.status !== "signing-in") return;
  takePending();
  dropThrough();
  Object.assign(app.accounts, { status: "signed-out", error: "" });
}

// A page load that carries a code and a state is the way back from accounts' page.
if (accountsClient && app.accounts.hop && !IN_APP && isHandoffReturn(location.search)) {
  app.accounts.status = "signing-in";
  const returned = location.href;
  history.replaceState(null, "", location.pathname);
  // A sign-in that fails leaves the one the browser already holds.
  void finishHandoff(returned).then(() => (webSession ? restoreSession() : undefined));
} else if (webSession) {
  app.accounts.checking = true;
  void trackRestore(restoreSession().finally(() => (app.accounts.checking = false)).then(() => undefined));
}
if (accountsClient && webSession) {
  accountsClient.onElsewhere((news) => (news === "signed-out" ? endSignIn("") : void restoreSession()));
  // For a launch with no network, and for a browser that carries no message between tabs.
  if (typeof document !== "undefined") document.addEventListener("visibilitychange", () => void (document.visibilityState === "visible" && restoreSession()));
}

// An app starts with its stored sign-in. One killed while the browser was open also
// starts with the return, or still waiting.
async function startAppSession(): Promise<void> {
  const browser = systemBrowser();
  const returned = browser ? await browser.takeReturn() : null;
  const kept = browser ? peekPending() : null;
  if (browser && !kept) takePending();
  if (kept && returned) {
    app.accounts.status = "signing-in";
    pending = kept;
    await finishHandoff(returned);
    await restoreSession();
    return;
  }
  await restoreSession();
  if (browser && kept) {
    if (app.accounts.status === "signed-out") app.accounts.status = "signing-in";
    pending = kept;
    listen(browser);
  }
}
if (accountsClient && app.accounts.hop && IN_APP) {
  void startAppSession();
  // A launch with no network keeps the token and retries when the app is next looked at.
  const retry = () => void (document.visibilityState === "visible" && restoreSession());
  if (typeof document !== "undefined") document.addEventListener("visibilitychange", retry);
}

/** Signs in with a passkey this account already holds. */
export function signIn(): Promise<void> {
  return startSignIn(() => accountsClient!.signIn());
}

/** Makes an account with a new passkey, and signs in to it. */
export function signUp(name: string): Promise<void> {
  return startSignIn(() => accountsClient!.signUp(name));
}

/** The account's passkeys. */
export async function listPasskeys(): Promise<{ passkeys: PasskeyInfo[]; googleLinked: boolean }> {
  try {
    return await accountsClient!.passkeys();
  } catch (error) {
    if (isSessionOver(error)) endSignIn("Your sign-in ended. Sign in again.");
    throw error;
  }
}

/** Sends the browser to accounts' page to make a passkey: a sign-in, then one button. */
export function createPasskeyOnAccounts(): Promise<void> {
  return signInThroughBrowser(true, "add");
}

/** A code for another browser: accounts' page confirms with a passkey, then shows it. */
export function addPasskeyOnAnotherBrowser(): Promise<void> {
  return signInThroughBrowser(true, "code");
}

/** Renames a passkey. */
export async function renamePasskey(id: string, label: string): Promise<PasskeyInfo> {
  return accountsClient!.renamePasskey(id, label);
}

export async function removePasskey(id: string): Promise<void> {
  await accountsClient!.removePasskey(id);
}

/** Asks the broker for the account's machines now, from the Check again button. */
export function refreshMachines(): Promise<void> {
  return refreshBrokered();
}

/** The read-aloud route, when this device is signed in to the broker (COI-6398). */
export const speechRoute = (): BrokerClient | null => (brokerClient && app.accounts.status === "signed-in" ? brokerClient : null);

/** The broker's half of app push, or null in a build with no Treehouse addresses. */
export const appRegistrar = brokerClient
  ? { register: (token: string, device: string, version?: string) => brokerClient.registerApp(token, device, version), unregister: (token: string) => brokerClient.unregisterApp(token) }
  : null;

const signOutHooks: (() => Promise<void>)[] = [];

/** Runs before sign-out, while the session can still speak for the account. */
export function beforeSignOut(hook: () => Promise<void>): void {
  signOutHooks.push(hook);
}

/** Renames a machine at accounts for every device. A reason in words, or null. */
export async function renameHost(host: Host, name: string): Promise<string | null> {
  if (!accountsClient || !host.brokered) return "Only a machine registered to your account can be renamed here.";
  const problem = hostNameProblem(name);
  if (problem) return problem;
  if (name === host.label) return null;
  const daemonId = host.brokered.daemonId;
  try {
    await accountsClient.renameDaemon(daemonId, name);
  } catch (error) {
    if (isSessionOver(error)) {
      endSignIn("Your sign-in ended. Sign in again.");
      return "Your sign-in ended, so the name was not changed.";
    }
    return accountsFailure(error);
  }
  namesEpoch++;
  accountNames.set(daemonId, name);
  const row = brokeredHostOf(daemonId);
  if (row) row.label = name;
  return null;
}

/** The listed host of a brokered machine, or undefined before the list has it. */
export const brokeredHostOf = (daemonId: string): Host | undefined => app.hosts.find((host) => host.brokered?.daemonId === daemonId);

/** Ends the sign-in here at once, and at accounts as far as it answers. */
export async function signOut(): Promise<void> {
  if (!accountsClient) return;
  await runSignOutHooks();
  endSignIn("");
  await accountsClient.signOut();
}

/** Signs every device out. It throws and stays signed in if accounts did not do it. */
export async function signOutEverywhere(): Promise<void> {
  if (!accountsClient) return;
  await runSignOutHooks();
  try {
    await accountsClient.signOutEverywhere();
  } catch (error) {
    if (!isSessionOver(error)) throw error;
    endSignIn("Your sign-in ended. Sign in again, then sign out everywhere.");
    return;
  }
  endSignIn("");
}

// A slow broker does not hold the sign-out up past a few seconds.
async function runSignOutHooks(): Promise<void> {
  await Promise.race([Promise.allSettled(signOutHooks.map((hook) => hook())), new Promise((done) => setTimeout(done, 3000))]);
}

// --- Treehouse hosted pages (COI-3773): the account's pages, one open in a reader ---

function pagesFailure(error: unknown, what: "list" | "open"): string {
  if (error instanceof PagesError) {
    if (error.code === "network") return "The pages server could not be reached. Check this device's connection, then try again.";
    if (error.code === "not_found") return PAGE_REMOVED;
    if (error.status === 401) return "The pages server did not accept this sign-in. Try again.";
  }
  if (error instanceof AccountsError && error.code === "network") return "Accounts could not be reached, so no pages could be asked for.";
  const said = accountsFailure(error);
  return what === "list" ? `The pages could not be listed. ${said}` : `The page could not be opened. ${said}`;
}

/** How soon a removed page leaves the list (COI-5636). The list is one small read. */
const PAGES_REFRESH_MS = 5_000;
// Request order, so a slow old list reply cannot bring a removed page back.
let pagesAsked = 0;
let pagesAnswered = 0;

/** A page the last list held and this one does not was removed. */
function dropRemovedPages(next: PageEntry[]): void {
  const kept = new Set(next.map((each) => each.page));
  for (const { page } of app.hostedPages.list) {
    if (kept.has(page)) continue;
    pagesClient?.drop(page);
    if (app.hostedPages.open?.page === page) app.hostedPages.open.removed = true;
  }
}

/** The account's pages again. A failure keeps the last list. */
async function refreshHostedPageList(): Promise<void> {
  if (!pagesClient || app.accounts.status !== "signed-in") return;
  const asked = ++pagesAsked;
  try {
    const list = await pagesClient.list();
    // The poll can be in flight across a sign-out, whose empty list stays.
    if (asked < pagesAnswered || app.accounts.status !== "signed-in") return;
    pagesAnswered = asked;
    dropRemovedPages(list);
    app.hostedPages.list = list;
    app.hostedPages.listed = true;
    // A page opened from a link had no list entry, so its first sighting is the baseline.
    const open = app.hostedPages.open;
    if (open && !open.updated) open.updated = app.hostedPages.list.find((each) => each.page === open.page)?.updated;
    app.hostedPages.listError = "";
    void refreshShareRequests();
  } catch (error) {
    if (isSessionOver(error)) endSignIn("Your sign-in ended. Sign in again.");
    else app.hostedPages.listError = pagesFailure(error, "list");
  }
}

// --- Seats' public link requests (COI-5733): the owner approves on a card ---

/** The pending requests. A 403 means links are off here, and a failure keeps the list. */
async function refreshShareRequests(): Promise<void> {
  if (!pagesClient || app.accounts.status !== "signed-in") return;
  try {
    const list = await pagesClient.shareRequests();
    if (app.accounts.status === "signed-in") app.hostedPages.requests.list = list;
  } catch (error) {
    if (error instanceof PagesError && error.status === 403 && app.accounts.status === "signed-in") app.hostedPages.requests.list = [];
  }
}

function requestFailure(error: unknown): string {
  if (error instanceof PagesError) {
    if (error.code === "digest_changed") return "The page changed after the seat asked, so this request no longer matches it. The seat can ask again.";
    if (error.code === "request_closed" || error.code === "not_found") return "That request was already answered or has lapsed.";
    if (error.code === "scan_refused") return "This page holds what looks like a secret, so it cannot be made public.";
    if (error.code === "quota") return "This account holds its most public links or bytes. End one first.";
    if (error.code === "network") return "The pages server could not be reached. Try again.";
  }
  return `The request could not be answered. ${accountsFailure(error)}`;
}

/** Approves a request. The click acknowledges personal data, which the card listed. */
export async function approveShareRequest(request: ShareRequest): Promise<void> {
  if (!pagesClient || app.hostedPages.requests.busy) return;
  const state = app.hostedPages.requests;
  Object.assign(state, { busy: request.id, error: "" });
  try {
    await pagesClient.approveShare(request.page, request.id, { acknowledge: request.findings.some((finding) => finding.kind === "personal") });
    state.list = state.list.filter((each) => each.id !== request.id);
  } catch (error) {
    if (isSessionOver(error)) return endSignIn("Your sign-in ended. Sign in again.");
    state.error = requestFailure(error);
    void refreshShareRequests();
  } finally {
    state.busy = "";
  }
}

/** Declines a request and tells the seat. */
export async function denyShareRequest(request: ShareRequest): Promise<void> {
  if (!pagesClient || app.hostedPages.requests.busy) return;
  const state = app.hostedPages.requests;
  Object.assign(state, { busy: request.id, error: "" });
  try {
    await pagesClient.denyShare(request.id);
    state.list = state.list.filter((each) => each.id !== request.id);
  } catch (error) {
    if (isSessionOver(error)) return endSignIn("Your sign-in ended. Sign in again.");
    state.error = requestFailure(error);
    void refreshShareRequests();
  } finally {
    state.busy = "";
  }
}

export function refreshHostedPages(): Promise<void> {
  return refreshHostedPageList();
}

/** Opens a hosted page in the reader. `fresh` signs a new URL, as Reload does. Answers
 * true when the pages server says the page was removed. */
export async function openHostedPage(page: string, options: { fresh?: boolean } = {}): Promise<boolean | void> {
  if (!pagesClient || app.hostedPages.opening === page) return;
  const entry = app.hostedPages.list.find((candidate) => candidate.page === page);
  app.hostedPages.opening = page;
  app.hostedPages.openError = "";
  try {
    const view = await pagesClient.view(page, options);
    if (app.hostedPages.opening !== page) return;
    const held = app.hostedPages.open?.page === page ? app.hostedPages.open.title : undefined;
    app.hostedPages.open = { page, title: entry?.title ?? held ?? "Page", url: view.url, expires: view.expires, load: (app.hostedPages.open?.load ?? 0) + 1, updated: entry?.updated };
    // So a browser reload comes back to this page.
    keepPage(page);
    if (!options.fresh) notePageOpened(page);
    if (entry) dismissPageNews([entry]);
    void loadPageShare(page);
  } catch (error) {
    if (app.hostedPages.opening !== page) return;
    if (isSessionOver(error)) return endSignIn("Your sign-in ended. Sign in again.");
    app.hostedPages.openError = pagesFailure(error, "open");
    if (error instanceof PagesError && error.code === "not_found") {
      app.hostedPages.open = null;
      void refreshHostedPageList();
      return error.status === 410;
    }
  } finally {
    if (app.hostedPages.opening === page) app.hostedPages.opening = "";
  }
}

/** A published page's own address, or null where this build knows of none. */
export function publishedPageAddress(page: string): string | null {
  return publishedAddress(page, CLIENT_ADDRESS);
}

/** Where a page the attached machine keeps opens in a browser, or null. */
export function keptPageAddress(page: string): string | null {
  const host = app.hosts.find((each) => each.id === app.attachedHostId);
  if (!host) return null;
  const daemonId = host.brokered?.daemonId ?? host.daemonId;
  const onAccount = daemonId !== undefined && app.accounts.status === "signed-in" && brokeredHostOf(daemonId)?.status.kind === "online";
  return keptAddress({ page, accountDaemonId: onAccount ? daemonId : undefined, hostAddress: host.brokered ? undefined : (host.dial ?? host.address) }, CLIENT_ADDRESS);
}

/** Where one short socket to a machine goes, and how a brokered one unlocks first.
 * `byPerson` lets a passkey answer, for a tap that asked. Throws with no account. */
export async function shortSocketTo(host: Host, byPerson = false): Promise<{ url: string; unlock: UnlockAsk | undefined }> {
  const via = host.brokered ? brokeredFor(accountsClient!, brokerClient!, host.brokered.daemonId) : null;
  const url = via ? await via.dial() : (host.dial ?? host.address);
  const unlock = via ? (byPerson ? via.unlock : (id: string, nonce: string) => accountsClient!.unlockBySession(id, nonce).then((grant) => grant.token)) : undefined;
  return { url, unlock };
}

/** The first machine that keeps a page (COI-5509). `silent` could not say, `locked` wants
 * a passkey, `answered` said no. Only `byPerson` runs a passkey (COI-6420). */
export async function findPageHost(page: string, byPerson = false): Promise<{ found: string | null; silent: string[]; locked: string[]; answered: number; removed?: boolean }> {
  const silent: string[] = [];
  const locked: string[] = [];
  let answered = 0;
  let removed = false;
  // One at a time: the broker caps how many tickets sit unused.
  for (const host of app.hosts.filter((each) => each.kind === "daemon")) {
    if (host.status.kind !== "online") {
      silent.push(host.label);
      continue;
    }
    try {
      const via = host.brokered ? brokeredFor(accountsClient!, brokerClient!, host.brokered.daemonId) : null;
      const url = via ? await via.dial() : (host.dial ?? host.address);
      // A brokered channel starts locked, so the account opens it first.
      const unlock = via ? (byPerson ? via.unlock : (id: string, nonce: string) => accountsClient!.unlockBySession(id, nonce).then((grant) => grant.token)) : undefined;
      const answer = await askForPage(url, page, undefined, unlock);
      if (answer.held) return { found: host.id, silent, locked, answered };
      answered++;
      removed ||= answer.removed;
    } catch (error) {
      (error instanceof Refusal ? locked : silent).push(host.label);
    }
  }
  return { found: null, silent, locked, answered, removed };
}

/** The attached daemon's notes, newest first. Only it can put its own away. */
export function attachedNotes(): Note[] {
  return (app.attachedHostId && app.notes[app.attachedHostId]) || [];
}

/** Hands a typed secret to the daemon. Nothing here keeps it past the card's field. */
export function answerSecret(id: string, value: string): void {
  delete app.secretNotice[id];
  app.connection?.answerSecret?.(id, value);
}

export function cancelSecret(id: string): void {
  delete app.secretNotice[id];
  app.connection?.cancelSecret?.(id);
}

/** Puts one note away on the attached daemon, for every device. */
export function dismissNote(id: string): void {
  app.noteNotice = "";
  app.connection?.dismissNote?.(id);
}

/** The attached daemon's secret forms, newest first. */
export function attachedSecrets(): SecretAsk[] {
  return Object.values(app.secrets).sort((a, b) => b.at - a.at);
}

/** The attached daemon's stashed drafts, newest first. Only it can act on them. */
export function attachedDrafts(): StashedDraft[] {
  return (app.attachedHostId && app.stash[app.attachedHostId]) || [];
}

export function restoreDraft(id: string): void {
  app.stashNotice = "";
  app.connection?.restoreDraft?.(id);
}

export function discardDraft(id: string): void {
  app.stashNotice = "";
  app.connection?.discardDraft?.(id);
}

export function seeDrafts(drafts: readonly StashedDraft[]): void {
  for (const draft of drafts) app.connection?.seeDraft?.(draft.id);
}

export function dismissPageNews(entries: readonly PageEntry[]): void {
  app.pagesSeen = withSeen(app.pagesSeen, entries);
  saveSeen(app.pagesSeen);
}

export function closeHostedPage(): void {
  const open = app.hostedPages.open;
  const title = app.hostedPages.list.find((each) => each.page === open?.page)?.title ?? open?.title;
  if (open && title) notePageClosed({ page: open.page, title, session: app.selectedSession, hosted: true });
  dropPage();
  resetPageShare();
  app.hostedPages.open = null;
  app.hostedPages.opening = "";
  app.hostedPages.openError = "";
}

// --- Public links (COI-5737): the open page as a link anyone can read ---

function resetPageShare(): void {
  Object.assign(app.hostedPages.share, { available: false, page: "", links: [], busy: false, error: "", findings: [], needsAck: false });
}

function shareFailure(error: unknown): string {
  if (error instanceof PagesError) {
    if (error.code === "network") return "The pages server could not be reached. Try again.";
    if (error.code === "not_found") return "That page is gone, or the link was already ended.";
    if (error.code === "scan_refused") return "This page holds what looks like a secret, so it cannot be made public. Remove it and publish the page again.";
    if (error.code === "quota") return "This account holds its most public links or bytes. End one first.";
  }
  return `The link could not be changed. ${accountsFailure(error)}`;
}

/** Reads the open page's links, and learns whether public links are offered at all. */
async function loadPageShare(page: string): Promise<void> {
  if (!pagesClient) return;
  const share = app.hostedPages.share;
  Object.assign(share, { page, available: false, links: [], busy: true, error: "", findings: [], needsAck: false });
  try {
    const links = await pagesClient.publicLinks(page);
    if (share.page === page) Object.assign(share, { available: true, links });
  } catch (error) {
    if (share.page !== page) return;
    // Off for this deployment or account is a 403, and the menu entry stays away.
    if (!(error instanceof PagesError) || error.status !== 403) share.error = shareFailure(error);
  } finally {
    if (share.page === page) share.busy = false;
  }
}

/** Makes the open page public. Personal data asks first, and a secret is refused. */
export async function makePagePublic(page: string, options: { acknowledge?: boolean } = {}): Promise<void> {
  if (!pagesClient || app.hostedPages.share.busy) return;
  const share = app.hostedPages.share;
  Object.assign(share, { busy: true, error: "", findings: [], needsAck: false });
  try {
    const link = await pagesClient.makePublic(page, { expires: share.expires, acknowledge: options.acknowledge });
    if (share.page === page) share.links = [link, ...share.links];
  } catch (error) {
    if (isSessionOver(error)) return endSignIn("Your sign-in ended. Sign in again.");
    if (error instanceof PagesError && (error.code === "needs_ack" || error.code === "scan_refused")) share.findings = error.findings;
    if (error instanceof PagesError && error.code === "needs_ack") share.needsAck = true;
    else share.error = shareFailure(error);
  } finally {
    share.busy = false;
  }
}

/** Ends a link. The copy answers 404 from the next request. */
export async function revokePagePublic(page: string, token: string): Promise<void> {
  if (!pagesClient || app.hostedPages.share.busy) return;
  const share = app.hostedPages.share;
  Object.assign(share, { busy: true, error: "" });
  try {
    await pagesClient.revokePublic(page, token);
    share.links = share.links.filter((link) => link.token !== token);
  } catch (error) {
    if (isSessionOver(error)) return endSignIn("Your sign-in ended. Sign in again.");
    if (error instanceof PagesError && error.code === "not_found") share.links = share.links.filter((link) => link.token !== token);
    else share.error = shareFailure(error);
  } finally {
    share.busy = false;
  }
}

/** The Lock button: ends this device's unlock and hides the host until the next one. */
export function lockNow(): void {
  app.connection?.lock?.();
}

/** Asks accounts for a new unlock token, for a brokered connection left locked. */
export function unlockAgain(): void {
  app.connection?.unlockAgain?.();
}

setInterval(() => {
  if (document.visibilityState === "visible") void refreshHostedPageList();
}, PAGES_REFRESH_MS);

setInterval(() => {
  if (document.visibilityState === "visible" && app.accounts.status === "signed-in") {
    void refreshBrokered();
    void syncAccountDismissals();
  }
}, BROKERED_REFRESH_MS);

/** Asks each online host that is not attached for its count again. */
export async function refreshCounts(): Promise<void> {
  if (counting || (typeof document !== "undefined" && document.visibilityState !== "visible")) return;
  counting = true;
  const others = app.hosts.filter((host) => host.kind === "daemon" && !host.brokered && host.status.kind === "online" && host.id !== app.attachedHostId);
  try {
    await Promise.all(
      others.map(async (host) => {
        try {
          const count = await probe(host.dial ?? host.address, undefined, undefined, undefined, undefined, (id, node) => {
            host.daemonId = id;
            host.node = node;
          }, (seen) => {
            host.seats = seen;
          });
          if (host.status.kind === "online" && host.id !== app.attachedHostId) host.status = { kind: "online", sessionCount: count };
        } catch {
          // Gone quiet since it last answered, so the usual check says so.
          if (host.status.kind === "online" && host.id !== app.attachedHostId) void checkHost(host);
        }
      }),
    );
  } finally {
    counting = false;
  }
}

/** The tile leaves with the daemon's next set. The dev preview has no daemon, so here. */
export function removeWidget(id: string): void {
  if (app.connection?.hasWidgets) app.connection.removeWidget?.(id);
  else app.widgets = app.widgets.filter((widget) => widget.id !== id);
}
