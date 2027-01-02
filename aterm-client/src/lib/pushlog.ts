// Every ping this device was sent, seen or not (COI-6416). The notices list drops a ping
// once it is read, so it cannot say what was sent.
import type { Notify } from "./protocol";

/** A ping, the machine it came from, and whether a person put it away as dealt with. */
export type Push = Notify & { host?: string; done?: true };

const KEY = "aterm.pushlog.v1";
/** A week is what the page promises. */
export const PUSH_DAYS = 7;
export const MAX_PUSHES = 200;
const DAY_MS = 86_400_000;

const isPush = (value: unknown): value is Push => {
  const note = value as Partial<Push> | null;
  return !!note && typeof note.id === "string" && typeof note.session === "string" && typeof note.title === "string" && typeof note.body === "string" && typeof note.at === "number";
};

/** Newest first, with a bad entry, an old one and a repeat left out. */
export function tidy(list: readonly Push[], now: number): Push[] {
  const seen = new Set<string>();
  const kept: Push[] = [];
  for (const note of [...list].sort((a, b) => b.at - a.at)) {
    if (now - note.at >= PUSH_DAYS * DAY_MS || seen.has(note.id)) continue;
    seen.add(note.id);
    kept.push(note);
  }
  return kept.slice(0, MAX_PUSHES);
}

export function parsePushes(text: string | null, now: number): Push[] {
  try {
    const raw: unknown = JSON.parse(text ?? "null");
    return Array.isArray(raw) ? tidy(raw.filter(isPush), now) : [];
  } catch {
    return [];
  }
}

export function loadPushes(now = Date.now()): Push[] {
  try {
    return parsePushes(localStorage.getItem(KEY), now);
  } catch {
    return [];
  }
}

export function storePushes(list: readonly Push[]): void {
  try {
    if (list.length) localStorage.setItem(KEY, JSON.stringify(list));
    else localStorage.removeItem(KEY);
  } catch {
    // Storage can be off (a private window). The list lasts until reload.
  }
}

/** The list with one more ping. A ping already listed keeps its place and its `done`. */
export const addPush = (list: readonly Push[], note: Push, now: number): Push[] => (list.some((each) => each.id === note.id) ? [...list] : tidy([note, ...list], now));

export const donePush = (list: readonly Push[], id: string): Push[] => list.map((note) => (note.id === id ? { ...note, done: true as const } : note));

export interface Sections {
  needs: Push[];
  fyi: Push[];
}

/** "Needs you" is the open asks by deadline, FYI is the rest newest first. `answered`
 * says a ping's ask was dealt with elsewhere, such as a page replied to. */
export function sections(list: readonly Push[], answered: (note: Push) => boolean): Sections {
  const open = (note: Push) => note.needs === true && !note.done && !answered(note);
  const needs = list.filter(open).sort((a, b) => (a.deadline ?? Infinity) - (b.deadline ?? Infinity) || b.at - a.at);
  const fyi = list.filter((note) => !open(note)).sort((a, b) => b.at - a.at);
  return { needs, fyi };
}

/** Whether a deadline has gone by. */
export const pastDue = (note: Push, now: number): boolean => note.deadline !== undefined && note.deadline <= now;
