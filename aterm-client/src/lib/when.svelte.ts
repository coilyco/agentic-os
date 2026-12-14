// When a transcript entry was written, in words, and how late it arrived (COI-4921).
import { createSubscriber } from "svelte/reactivity";

import { ageText } from "./age";
import { replyAge } from "./last-reply";

const TICK_MS = 10_000;

let current = Date.now();
// One timer for every label on screen, running only while one is mounted.
const watch = createSubscriber((update) => {
  const tick = () => {
    current = Date.now();
    update();
  };
  tick();
  const timer = setInterval(tick, TICK_MS);
  return () => clearInterval(timer);
});

/** The time now, which anything reading it redraws on as it moves. */
export function now(): number {
  watch();
  return current;
}

// A phone has no hover, so a tap on any time shows every one as a clock time.
export const times = $state({ clock: false });

export const relativeTime = (at: number, from: number): string => replyAge(at, from);

/** The clock time, with the day once it is not today. */
export function clockTime(at: number, from: number): string {
  const then = new Date(at);
  const today = new Date(from);
  const time: Intl.DateTimeFormatOptions = { hour: "numeric", minute: "2-digit" };
  if (then.toDateString() === today.toDateString()) return then.toLocaleTimeString([], time);
  const year: Intl.DateTimeFormatOptions = then.getFullYear() === today.getFullYear() ? {} : { year: "numeric" };
  return then.toLocaleString([], { month: "short", day: "numeric", ...year, ...time });
}

/** The whole date and time, for a hover. */
export const fullTime = (at: number): string =>
  new Date(at).toLocaleString([], { weekday: "short", month: "short", day: "numeric", year: "numeric", hour: "numeric", minute: "2-digit" });

/** The late marker's words. The daemon decides what is late, not this. */
export function lateText(sentAt: number | undefined, at: number): string {
  const by = sentAt === undefined ? "" : ageText(Math.max(0, (at - sentAt) / 1000));
  return by ? `Delivered ${by} late` : "Delivered late";
}
