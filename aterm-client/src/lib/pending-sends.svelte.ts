// A message just sent, shown in the transcript before the harness writes it (COI-3690).
import { bangCommand } from "./bang";
import { parseSent } from "./sent-images";
import { parseBash, type TranscriptItem } from "./transcript";

/** After this the entry says the seat did not take it. A late prompt still settles it. */
export const UNSENT_AFTER_MS = 30_000;
/** How far before the send a prompt's stamp may sit and still be it, for clock drift. */
export const SKEW_MS = 60_000;

export interface PendingSend {
  id: number;
  text: string;
  /** How many images went with it. With no words, the entry names them. */
  images: number;
  /** Each image's upload path, which this device's own copy is held under (COI-3800). */
  paths: string[];
  /** When the person pressed send, in ms on this device. */
  at: number;
  /** `dropped`: the link died before the host confirmed it (COI-3987). */
  state: "pending" | "unsent" | "dropped";
}

const held = $state<Record<string, PendingSend[]>>({});
// A prompt resolves one send, so two sends of the same words stay two.
const claimed = new Set<string>();
const timers = new Map<number, ReturnType<typeof setTimeout>>();
let nextId = 1;

export const pendingFor = (key: string): readonly PendingSend[] => held[key] ?? [];

/** The words as one line, since a harness may fold a break. */
const flat = (text: string): string => text.replace(/\s+/g, " ").trim();

/** Equal, or the prompt ends with them: an image's path sits before the words. */
export function sameWords(sent: string, prompt: string): boolean {
  const a = flat(sent);
  const b = flat(prompt);
  return a !== "" && (b === a || b.endsWith(a));
}

/** Whether `prompt` records `send`. An upload path is unique to one send, so naming it
 * settles it (COI-3964, references/seat-views.md). */
export function tookSend(send: Pick<PendingSend, "text" | "paths">, prompt: string): boolean {
  // A "!" line is recorded as its command inside shell-mode tags (COI-4149).
  const bash = parseBash(prompt);
  if (bash) {
    const command = bangCommand(send.text);
    return bash.command !== undefined && command !== undefined && command !== "" && flat(command) === flat(bash.command);
  }
  if (send.paths.some((path) => prompt.includes(path))) return true;
  if (send.text) return sameWords(send.text, prompt);
  const { words, paths } = parseSent(prompt);
  return words === "" && (paths.length > 0 || MARKER_ONLY.test(flat(prompt)));
}

/** A picture's marker in any harness's spelling, such as `[Image #1]`. */
const MARKER_ONLY = /^(\[image[^\]]*\]\s*)+$/i;

/** The words an entry shows. A send of only pictures names them. */
export function shownText(send: Pick<PendingSend, "text" | "images">): string {
  if (send.text) return send.text;
  return send.images === 1 ? "An image sent" : `${send.images} images sent`;
}

function arm(key: string, id: number): void {
  clearTimeout(timers.get(id));
  timers.set(
    id,
    setTimeout(() => {
      timers.delete(id);
      const entry = held[key]?.find((one) => one.id === id);
      if (entry) entry.state = "unsent";
    }, UNSENT_AFTER_MS),
  );
}

export function notePending(key: string, text: string, at = Date.now(), images = 0, paths: string[] = []): number {
  const id = nextId++;
  held[key] = [...(held[key] ?? []), { id, text, images, paths, at, state: "pending" }];
  arm(key, id);
  return id;
}

/** A dropped send tried again: the same entry, waiting once more. */
export function retrySend(id: number): PendingSend | undefined {
  for (const key of Object.keys(held)) {
    const send = held[key]?.find((one) => one.id === id);
    if (!send) continue;
    send.state = "pending";
    send.at = Date.now();
    arm(key, id);
    return { ...send };
  }
  return undefined;
}

function drop(key: string, ids: ReadonlySet<number>): void {
  for (const id of ids) {
    clearTimeout(timers.get(id));
    timers.delete(id);
  }
  const left = (held[key] ?? []).filter((one) => !ids.has(one.id));
  if (left.length) held[key] = left;
  else delete held[key];
}

/** The send was refused and its words went back, or the person dismissed it. */
export function cancelPending(id: number): void {
  for (const key of Object.keys(held)) {
    if (held[key]?.some((one) => one.id === id)) drop(key, new Set([id]));
  }
}

/** How far a press may come before its first input leaves, as images upload between. */
const PRESS_SLACK_MS = 60_000;

/** The link dropped before the host confirmed input from `since` on. Those sends say so
 * at once, and a late arrival still settles them. */
export function markDropped(key: string, since: number): void {
  for (const send of held[key] ?? []) {
    if (send.at < since - PRESS_SLACK_MS || send.state === "dropped") continue;
    clearTimeout(timers.get(send.id));
    timers.delete(send.id);
    send.state = "dropped";
  }
}

// Words a person took back from a dropped send, for the seat's composer to pick up.
const returned = $state<Record<string, string>>({});

/** Takes the send out of the transcript and hands its words to the composer. */
export function putBack(id: number): void {
  for (const key of Object.keys(held)) {
    const send = held[key]?.find((one) => one.id === id);
    if (!send) continue;
    if (send.text) returned[key] = returned[key] ? `${returned[key]}\n${send.text}` : send.text;
    drop(key, new Set([id]));
  }
}

/** The words put back for this seat, once. */
export function takeBack(key: string): string | undefined {
  const words = returned[key];
  if (words !== undefined) delete returned[key];
  return words;
}

/** The earliest stamp a waiting send's prompt could carry, if one waits. */
export function waitingSince(key: string): number | undefined {
  const waiting = held[key];
  if (!waiting?.length) return undefined;
  return Math.min(...waiting.map((one) => one.at)) - SKEW_MS;
}

/** A page that starts before every waiting send is the last that could hold one. */
export function readPast(items: readonly TranscriptItem[], since: number): boolean {
  const first = items.find((item) => item.at !== undefined);
  return first?.at !== undefined && first.at < since;
}

/** Resolves what `items` carry. Fresh items are news whatever their stamp says.
 * A first read trusts only a stamp near or after the send. Returns the count. */
export function settlePending(key: string, items: readonly TranscriptItem[], fresh: boolean): number {
  const waiting = held[key];
  if (!waiting?.length) return 0;
  const done = new Set<number>();
  for (const send of waiting) {
    const hit = items.find(
      (item) =>
        item.kind === "prompt" &&
        item.text !== undefined &&
        !claimed.has(`${key}|${item.id}`) &&
        tookSend(send, item.text) &&
        (fresh || (item.at !== undefined && item.at >= send.at - SKEW_MS)),
    );
    if (!hit) continue;
    claimed.add(`${key}|${hit.id}`);
    done.add(send.id);
  }
  if (done.size) drop(key, done);
  return done.size;
}
