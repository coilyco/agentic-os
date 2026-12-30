// Saves where this device is on every view change, and takes the app back there when the
// system discarded it and it started cold (COI-6279). Only the Android app restores.
import { app } from "./app.svelte";
import { IN_APP } from "./build";
import { openPageFromNotification, openSeatFromNotification, pageWait } from "./push.svelte";
import { seatSidebar } from "./seat-sidebar.svelte";
import { clearSpot, loadSpot, sameSpot, storeSpot, type Spot } from "./spot";
import type { SideTab } from "./side-tab";

/** How long a restore may wait for its machine and sign-in before the app stays home. */
const WAIT_MS = 120_000;

// Read when this file loads, before any effect runs, so the home screen of a cold start
// is never saved over the place it is about to leave for.
const saved = IN_APP ? loadSpot() : null;

/** The place being returned to. Saving holds still until it is reached or given up. */
export const spot = $state<{ waiting: Spot | null }>({ waiting: saved });

let kept: Spot | null = saved;
let started = false;
let scrollTo: { page: string; y: number } | null = null;
let seatHint: { seat: string; tab: SideTab | null; sheet: boolean } | null = null;
let giveUp: ReturnType<typeof setTimeout> | undefined;

/** Reopens the saved place. The page or seat opens once its machine can be read. */
export function restoreSpot(): void {
  if (!saved || !spot.waiting) return;
  started = true;
  giveUp = setTimeout(() => (spot.waiting = null), WAIT_MS);
  if (saved.kind === "page") {
    scrollTo = { page: saved.page, y: saved.scroll };
    openPageFromNotification(saved.page, saved.host);
    // A page gone by now sends the app home without a word.
    pageWait.quiet = true;
  } else {
    seatHint = { seat: saved.seat, tab: saved.tab, sheet: saved.sheet };
    openSeatFromNotification(saved.seat);
  }
}

/** The launch address named a place, which wins over the saved one. */
export function abandonSpot(): void {
  spot.waiting = null;
  kept = null;
}

/** Where the screen is now, or null on a list, settings or anything with no place. */
export function currentSpot(): Spot | null {
  if (app.settingsOpen || app.configurationOpen || app.linearOpen || app.notificationsOpen) return null;
  const at = Date.now();
  if (app.pageOpen) {
    const host = app.hosts.find((each) => each.id === app.attachedHostId);
    return { kind: "page", page: app.pageOpen, host: host?.brokered?.daemonId ?? host?.daemonId ?? null, scroll: 0, at };
  }
  if (app.hostedPages.open) return { kind: "page", page: app.hostedPages.open.page, host: null, scroll: 0, at };
  if (app.selectedSession) return { kind: "seat", seat: app.selectedSession, tab: seatSidebar.tab, sheet: seatSidebar.open, at };
  return null;
}

/** Run when the view changes: the place is saved, or forgotten once the app is home. */
export function settleSpot(now: Spot | null, pageGone: boolean): void {
  const waiting = spot.waiting;
  if (waiting && !started) return;
  if (waiting) {
    // A person who goes elsewhere first wins, and a page that never came ends the wait.
    const reached = now !== null && sameSpot(waiting, now);
    if (!reached && now === null && !(waiting.kind === "page" && pageGone)) return;
    clearTimeout(giveUp);
    spot.waiting = null;
  }
  if (!now) {
    kept = null;
    clearSpot();
    return;
  }
  const scroll = now.kind === "page" && kept?.kind === "page" && kept.page === now.page ? kept.scroll : 0;
  kept = now.kind === "page" ? { ...now, scroll } : now;
  storeSpot(kept);
}

/** A page frame reports where it is scrolled. */
export function noteScroll(page: string, y: number): void {
  if (spot.waiting || kept?.kind !== "page" || kept.page !== page || !Number.isFinite(y)) return;
  kept = { ...kept, scroll: Math.max(0, Math.round(y)), at: Date.now() };
  storeSpot(kept);
}

/** The scroll to give a page's frame once, as it loads, else 0. */
export function takeScroll(page: string): number {
  if (scrollTo?.page !== page) return 0;
  const { y } = scrollTo;
  scrollTo = null;
  return y;
}

/** The sidebar a restored seat opens with, once, else null. */
export function takeSeatHint(seat: string): { tab: SideTab | null; sheet: boolean } | null {
  if (seatHint?.seat !== seat) return null;
  const { tab, sheet } = seatHint;
  seatHint = null;
  return { tab, sheet };
}
