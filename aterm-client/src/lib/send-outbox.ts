// The steps of a send that fall due after its first frame (COI-4409). A phone freezes
// its timers in the background and its link dies under them, so a step waits for a link
// that can type, never for a timer alone. A final Enter whose link died unconfirmed goes
// again, since pasted words wait in the seat's box until something submits them.

/** How long a held step waits for the link before it is let go. */
export const HOLD_MS = 10 * 60_000;
/** How often a due step that finds no link looks again. */
const RECHECK_MS = 500;
/** How long a sent Enter stays re-armable before its fate is taken as settled. */
const SETTLE_MS = 30_000;

interface Step {
  key: string;
  run: () => void;
  ready: () => boolean;
  final: boolean;
  due: number;
  expires: number;
  /** When it last went out, so a link lost with it unconfirmed can send it again. */
  sentAt?: number;
  /** A look is already booked, so a wake does not stack another. */
  looking?: boolean;
}

const steps = new Set<Step>();
let listening = false;

function look(step: Step, ms: number): void {
  if (step.looking) return;
  step.looking = true;
  setTimeout(() => {
    step.looking = false;
    attempt(step);
  }, ms);
}

function attempt(step: Step): void {
  const now = Date.now();
  if (!steps.has(step) || step.sentAt !== undefined) return;
  if (now > step.expires) return void steps.delete(step);
  // A timer can fire a millisecond ahead of the clock, so an early look books the rest.
  if (now < step.due) return look(step, step.due - now);
  // Nothing says when the link is back, so a due step keeps looking.
  if (!step.ready()) return look(step, RECHECK_MS);
  step.sentAt = now;
  step.run();
  // A step that went out stays only while its loss can still be told.
  setTimeout(() => steps.delete(step), step.final ? SETTLE_MS : 0);
}

/** Runs what is due, oldest first, on a link that can type. */
export function flushHeld(): void {
  for (const step of [...steps].sort((a, b) => a.due - b.due)) attempt(step);
}

/** Runs `run` after `ms`, or as soon after as the link can type. */
export function later(key: string, run: () => void, ms: number, ready: () => boolean, final = false): void {
  listen();
  const now = Date.now();
  const step: Step = { key, run, ready, final, due: now + ms, expires: now + ms + HOLD_MS };
  steps.add(step);
  setTimeout(() => attempt(step), ms);
}

/** The link died with this seat's input unconfirmed since `since`: resend its Enter. */
export function resend(key: string, since: number): void {
  for (const step of steps) {
    if (step.key !== key || !step.final || step.sentAt === undefined || step.sentAt < since) continue;
    step.sentAt = undefined;
    step.due = Date.now();
    step.expires = step.due + HOLD_MS;
  }
  flushHeld();
}

// A return to the page, the network, or focus is when frozen work can finally go.
function listen(): void {
  if (listening || typeof window === "undefined") return;
  listening = true;
  const wake = () => {
    if (document.visibilityState !== "hidden") flushHeld();
  };
  window.addEventListener("online", wake);
  window.addEventListener("focus", wake);
  document.addEventListener("visibilitychange", wake);
}
