import { app, appRegistrar, applyRoute, beforeSignOut, brokeredHostOf, findPageHost, openByPerson, openHostedPage, openNotifications, openPage, openSeat, placeNow, refreshHostedPages, selectHost, signIn, signInThroughBrowser } from "./app.svelte";
import { pushlog } from "./pushlog.svelte";
import { restoreUnderway } from "./web-session";
import { IN_APP } from "./build";
import { disableAppPush, dueForRegistration, enableAppPush, listenForPushTaps, listenForTokenRefresh, loadAppPushOn, reRegister, reRegisterRefusal, refusal, SIGNED_OUT, storeAppPushOn, takeTap, type PushTap } from "./app-push";
import { approvalIdOfTag } from "./approvals";
import { focusApproval } from "./approvals.svelte";
import { chime } from "./chime";
import { askedBefore, askPermission, listenForTaps, nativeCore, permissionOf, rememberAsked, showNative, type Tapped } from "./native-notify";
import { noticeFor, SeenIds, wantsDesktopNotice } from "./notify";
import { dropPage, hostFromLocation, keepPage, keptHost, keptPage, pageFromLocation, pagePath } from "./page-link";
import type { Notify } from "./protocol";
import { disablePush, enablePush, liveBrowser, loadPushHosts, lockedMessage, PushError, pushIsOn, pushUnavailable, resolveSeat, seatFromLocation, storePushHosts, type PendingSeat } from "./push";
import { parseHash, type Route } from "./route";
import { needsPasskey } from "./typing";

/** The Web Push switch: reads on, a call in flight, and why the last one failed. */
export const push = $state({ on: false, busy: false, message: "", failed: false });

let hosts = loadPushHosts();
let pending: PendingSeat | null = null;

const attachedAddress = () => app.hosts.find((host) => host.id === app.attachedHostId)?.address;

/** Why the switch cannot work on this page at all, shown beside it. Null when it can. */
export const pushBlocked = () => pushUnavailable();

/** Reads the browser's subscription for the attached host, on attach and reconnect. */
export async function syncPush(): Promise<void> {
  if (!app.webPush || pushBlocked()) {
    push.on = false;
    return;
  }
  try {
    push.on = pushIsOn((await liveBrowser().existing()) !== null, hosts, attachedAddress());
  } catch {
    push.on = false;
  }
}

/** Flips the switch. A failure leaves it where it was and says why. */
export async function setPush(want: boolean): Promise<void> {
  const channel = app.connection?.push;
  const address = attachedAddress();
  if (!channel || !address || push.busy) return;
  push.busy = true;
  push.message = "";
  push.failed = false;
  try {
    if (want) {
      if (needsPasskey(app.typing)) throw new PushError(lockedMessage(placeNow()));
      await enablePush(channel, liveBrowser(), placeNow());
      hosts = [...new Set([...hosts, address])];
    } else {
      await disablePush(channel, liveBrowser());
      hosts = hosts.filter((each) => each !== address);
    }
    storePushHosts(hosts);
    push.on = want;
  } catch (error) {
    push.failed = true;
    push.message = error instanceof Error ? error.message : String(error);
  } finally {
    push.busy = false;
  }
}

/** The daemon addresses this browser subscribed through. */
export const pushHostAddresses = (): readonly string[] => hosts;

/** Records that this browser now is, or no longer is, subscribed through a host's address
 * (COI-6554), then reads the switch again since the attached host may be the one. */
export function rememberPushHost(address: string, on: boolean): void {
  hosts = on ? [...new Set([...hosts, address])] : hosts.filter((each) => each !== address);
  storePushHosts(hosts);
  void syncPush();
}

/** The seat is on a host this browser subscribed through, so reach it. */
function reachPushHost(): void {
  const current = attachedAddress();
  if (current !== undefined && hosts.includes(current)) return;
  const host = app.hosts.find((each) => hosts.includes(each.address));
  if (!host) return;
  // A host still being probed attaches itself when it answers.
  if (host.status.kind === "online") selectHost(host);
  else app.selectedHostId = host.id;
}

/** A tapped notification names a seat, which opens once the host lists it. */
export function openSeatFromNotification(session: string): void {
  pending = { session, until: null };
  reachPushHost();
  settleSeat();
}

/** A page a link named, not on screen yet (COI-5509). `found` keeps it, `missing` could
 * not say, `locked` wants a passkey, `answered` said no (COI-6420). */
export const pageWait = $state({ page: null as string | null, host: null as string | null, found: null as string | null, missing: null as string[] | null, locked: [] as string[], answered: 0, removed: false, quiet: false });
// The page and machines last searched, so one change of roster searches once.
let sought = "";
// Each waiting page picks its machine once, so a person can still go elsewhere.
let reached: string | null = null;

/** A tap or the address names a page, which opens once it can be read. */
export function openPageFromNotification(page: string, host: string | null = null): void {
  reached = null;
  keepPage(page, host);
  settlePage();
  // Signed out in a browser, sign-in starts here, once per call, after any restore.
  // Which browsers allow it: .agents/skills/tooling-aterm-client/references/page-open.md
  const signInIfOut = () => {
    if (IN_APP || pageWait.page !== page || !app.hostedPages.configured || app.accounts.status !== "signed-out") return;
    void (app.accounts.hop ? signInThroughBrowser() : signIn());
  };
  const restore = restoreUnderway();
  if (restore) void restore.then(signInIfOut);
  else signInIfOut();
}

export function stopPageWait(): void {
  dropPage();
  endPageWait();
}

/** The wait is over and the kept page stays, so a reload comes back to it. */
function endPageWait(): void {
  Object.assign(pageWait, { page: null, host: null, found: null, missing: null, locked: [], answered: 0, removed: false, quiet: false });
  sought = "";
}

/** Selects the machine that keeps the waiting page, once it can be. */
function reachPageHost(id: string | undefined, page: string): void {
  const host = app.hosts.find((each) => each.id === id);
  if (!host || reached === page || host.status.kind === "unreachable") return;
  reached = page;
  if (app.attachedHostId !== host.id) selectHost(host);
}

/** Run on a change of sign-in, machines or their pages. A published page's list is read
 * first, so the reader has the title. */
export function settlePage(): void {
  const page = keptPage();
  const host = keptHost();
  // On screen already: setting the wait then ending it would wake this effect forever.
  if (page && app.hostedPages.open?.page === page && !app.artifacts[page]) return endPageWait();
  if (pageWait.page !== page) {
    endPageWait();
    pageWait.page = page;
  }
  pageWait.host = host;
  if (!page) return;
  // The attached machine keeps it and has just listed it.
  if (app.artifacts[page]) {
    stopPageWait();
    openPage(page);
    return;
  }
  // A client a daemon serves has no account, so the page is that daemon's machine's.
  if (!app.hostedPages.configured) return reachPageHost("local", page);
  if (app.accounts.status !== "signed-in") return;
  if (host) return reachPageHost(brokeredHostOf(host)?.id, page);
  if (pageWait.found) return reachPageHost(pageWait.found, page);
  void seekPage(page);
}

/** A page whose address names no machine is a published one, or one a machine says it
 * keeps (COI-5509). */
async function seekPage(page: string, byPerson = false): Promise<void> {
  // The machines must be listed and past their first check before one can be ruled out.
  if (!app.accounts.listed || app.hosts.some((each) => each.status.kind === "checking")) return;
  const online = app.hosts.filter((each) => each.status.kind === "online").map((each) => each.id);
  const search = [page, ...online.sort()].join(" ");
  if (search === sought) return;
  sought = search;
  const moved = (): boolean => sought !== search || keptPage() !== page;
  pageWait.missing = null;
  pageWait.removed = false;
  await refreshHostedPages();
  if (moved()) return;
  let silent: string[] = [];
  let locked: string[] = [];
  let answered = 0;
  let removed = false;
  if (!app.hostedPages.list.some((each) => each.page === page)) {
    const answer = await findPageHost(page, byPerson);
    if (moved()) return;
    silent = answer.silent;
    locked = answer.locked;
    answered = answer.answered;
    removed = answer.removed === true;
    if (answer.found) {
      pageWait.found = answer.found;
      return reachPageHost(answer.found, page);
    }
  }
  const gone = await openHostedPage(page);
  if (moved()) return;
  if (app.hostedPages.open?.page === page) return endPageWait();
  pageWait.removed = removed || gone === true;
  pageWait.locked = locked;
  pageWait.answered = answered;
  pageWait.missing = silent;
}

/** The Unlock under a page link no machine could answer for: a passkey, or a fresh
 * sign-in where it was kept. The search runs again after. */
export function unlockPageSearch(): void {
  const page = pageWait.page;
  if (!page) return;
  if (app.accounts.restored) return void signInThroughBrowser(true);
  sought = "";
  void seekPage(page, true);
}

/** A tap opens the Notifications page on that ping's row (COI-6416). A tap naming no
 * ping, as the Mac's, takes the newest one its seat and page sent. */
const openTapped = (tapped: Tapped): void => {
  const named = tapped.note ?? pushlog.list.find((each) => each.session === tapped.session && each.page === tapped.page)?.id;
  openNotifications(named ?? null);
};

// A panel route waits for the machine to attach, which resets the panels as it does.
let pendingRoute: Route | null = null;

/** Run when the attached host or its sessions change. */
export function settleSeat(): void {
  if (pendingRoute && app.attachedHostId !== null) {
    applyRoute(pendingRoute);
    pendingRoute = null;
  }
  const result = resolveSeat(
    pending,
    app.attachedHostId !== null,
    app.sessions.map((session) => session.id),
    Date.now(),
  );
  pending = result.keep;
  // The tap is the click. It waits SEAT_WAIT_MS for the seat to be listed.
  if (result.select) openByPerson(result.select);
}

/** Takes the seat a tapped notification launched with out of the address. */
export function takeLaunchSeat(): boolean {
  const seat = seatFromLocation(location.search);
  const page = pageFromLocation(location.search, location.pathname);
  const host = page ? hostFromLocation(location.search) : null;
  // The older `?page=` form lands on the page's own path (COI-5509).
  if (seat || page) history.replaceState(null, "", (page ? pagePath(import.meta.env.BASE_URL, page) : location.pathname) + location.hash);
  if (!page) {
    if (seat) openSeatFromNotification(seat);
    return seat !== null;
  }
  openPageFromNotification(page, host);
  return true;
}

/** Shows the screen a linked address names, such as `#/settings`, and clears it. */
export function takeLaunchRoute(): boolean {
  const route = parseHash(location.hash);
  if (!route) return false;
  // Off the address first, so the screen's own entry is the one that writes it back.
  history.replaceState(history.state, "", location.pathname + location.search);
  if (route.kind === "seat") openSeatFromNotification(route.id);
  else {
    pendingRoute = route;
    applyRoute(route);
  }
  return true;
}

const seenNotes = new SeenIds();

let askedNative = false;

/** In the app, asks the system once ever, from the foreground, where a prompt can show.
 * Later pings show only what was allowed, and a no is remembered, not asked again. */
export async function askNativeOnce(): Promise<void> {
  const core = nativeCore();
  if (!core || askedNative || askedBefore()) return;
  askedNative = true;
  if ((await permissionOf(core)) !== "ask") return;
  // Marked before the dialog, so a kill with it showing still counts as asked.
  rememberAsked();
  await askPermission(core);
}

/** In the app, a tap on a notification opens the seat it names. Returns how to stop. */
export async function listenForNativeTaps(): Promise<() => void> {
  const core = nativeCore();
  return core ? listenForTaps(core, openTapped) : () => {};
}

/** A coordinator ping: the chime if Sound is on, and a notice if the browser allows.
 * The tap opens the sending seat, as a Web Push does. Each id is handled once. */
export async function handleNotify(note: Notify): Promise<void> {
  if (!seenNotes.first(note.id)) return;
  if (app.alerts.sound) chime();
  const seen = { focused: typeof document !== "undefined" && document.hasFocus(), openSeat: openSeat() };
  if (!wantsDesktopNotice(seen, note)) return;
  // No system notice, whether it was refused or never allowed, leaves the page to say it.
  const sayHere = () => void (app.noticeToast = note);
  const core = nativeCore();
  if (core) {
    // The app shows it through the system, only while the person is not on that seat.
    try {
      if ((await permissionOf(core)) === "granted") await showNative(core, note);
      else sayHere();
    } catch {
      sayHere();
    }
    return;
  }
  if (typeof Notification === "undefined" || Notification.permission !== "granted") return sayHere();
  const { title, options } = noticeFor(note);
  try {
    const registration = await navigator.serviceWorker?.getRegistration();
    if (registration) {
      await registration.showNotification(title, options);
      return;
    }
    const shown = new Notification(title, options);
    shown.onclick = () => {
      window.focus();
      openTapped({ session: note.session, ...(note.page ? { page: note.page } : {}), note: note.id });
    };
  } catch {
    sayHere();
  }
}

// --- Push with the app closed, in the Mac and Android apps ---

/** The app's switch: the push plugin's token, registered with the broker. */
export const appPush = $state({ on: loadAppPushOn(), busy: false, message: "", failed: false });

const android = () => typeof navigator !== "undefined" && /Android/i.test(navigator.userAgent);

/** True in the app with a Treehouse account surface. A browser keeps Web Push. */
export const appPushShown = (): boolean => nativeCore() !== null && appRegistrar !== null && app.accounts.configured;

/** Why the switch cannot turn on now, shown beside it. Null when it can. */
export const appPushBlocked = (): string | null => (app.accounts.status === "signed-in" ? null : SIGNED_OUT);

/** Flips the app's switch. A failure leaves it where it was and says why. */
export async function setAppPush(want: boolean): Promise<void> {
  const core = nativeCore();
  if (!core || !appRegistrar || appPush.busy) return;
  appPush.busy = true;
  appPush.message = "";
  appPush.failed = false;
  registerFailed = false;
  try {
    if (want) await enableAppPush(core, appRegistrar);
    // Signed out, sign-out already dropped the token, so off is only kept here.
    else if (app.accounts.status === "signed-in") await disableAppPush(core, appRegistrar);
    appPush.on = want;
    storeAppPushOn(want);
  } catch (error) {
    appPush.failed = true;
    appPush.message = refusal(error, android());
  } finally {
    appPush.busy = false;
  }
}

let registering: Promise<void> | null = null;
let registerFailed = false;
let registeredAt: number | null = null;

/** On each sign-in with the switch on, the broker gets this launch's token. A failure
 * past the retries shows beside the switch, which alone reads on (COI-5280). */
export function registerOnSignIn(): Promise<void> {
  const core = nativeCore();
  if (!core || !appRegistrar || !appPush.on || app.accounts.status !== "signed-in") return Promise.resolve();
  registering ??= (async () => {
    try {
      const result = await reRegister(core, appRegistrar!, { proceed: () => appPush.on && app.accounts.status === "signed-in" });
      if (result.ok) {
        // Only this path's own message goes, never the refusal of a flip of the switch.
        if (registerFailed) {
          appPush.failed = false;
          appPush.message = "";
        }
        registerFailed = false;
        registeredAt = Date.now();
      } else if (appPush.on && app.accounts.status === "signed-in") {
        registerFailed = true;
        appPush.failed = true;
        appPush.message = reRegisterRefusal(result.error, android());
      }
    } finally {
      registering = null;
    }
  })();
  return registering;
}

/** The app is on screen again or its link came back: a registration that gave up tries
 * once more, and an old one is sent again so a dropped token is put back. */
export function retryRegistration(): void {
  if (registerFailed || dueForRegistration(registeredAt, Date.now())) void registerOnSignIn();
}

let pendingTap: PushTap | null = null;

/** A tapped push names a machine, which is listed only once the account is signed in. */
export function openPushTap(tap: PushTap): void {
  pendingTap = tap;
  settlePushTap();
}

/** Run when the host list changes: the machine is listed, so open it, then its seat. */
export function settlePushTap(): void {
  const tap = pendingTap;
  const host = tap ? brokeredHostOf(tap.daemonId) : undefined;
  // A page belongs to the account, so it waits for no machine.
  if (tap?.page) {
    pendingTap = null;
    openPageFromNotification(tap.page);
    return;
  }
  if (!tap || !host) return;
  pendingTap = null;
  if (app.attachedHostId !== host.id) {
    if (host.status.kind === "online") selectHost(host);
    else app.selectedHostId = host.id;
  }
  // An approval's push opens its prompt, with the button pressed on it if any.
  const approval = tap.kind === "approval" ? approvalIdOfTag(tap.tag) : null;
  if (approval) focusApproval(approval, tap.choice ?? null);
  // Not openSeatFromNotification: its Web Push host would win over the tapped machine.
  if (tap.session) {
    pending = { session: tap.session, until: null };
    settleSeat();
  }
}

/** The app's push: a tap that launched it, taps while it runs, and a rotated token. */
export async function startAppPush(): Promise<() => void> {
  const core = nativeCore();
  if (!core) return () => {};
  beforeSignOut(async () => {
    if (appRegistrar && appPush.on) await disableAppPush(core, appRegistrar).catch(() => undefined);
  });
  const launched = await takeTap(core);
  if (launched) openPushTap(launched);
  const stopTaps = await listenForPushTaps(core, openPushTap);
  const stopRefresh = await listenForTokenRefresh(core, () => void registerOnSignIn());
  return () => {
    stopTaps();
    stopRefresh();
  };
}
