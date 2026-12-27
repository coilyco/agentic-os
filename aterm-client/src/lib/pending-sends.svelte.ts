// A message just sent, shown in the transcript before the harness writes it.
import { bangCommand } from "./bang";
import { newSendId, type ComposeReceipt } from "./compose";
import { isImagePath } from "./images";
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
  /** `dropped`: the link died before the host confirmed it (COI-3987). `failed`: the host
   * took it and could not type it, so its retry is a new send (COI-4414). */
  state: "pending" | "unsent" | "dropped" | "failed";
  /** Set when the send went as a `compose` frame. A retry repeats it and types once. */
  sendId?: string;
  /** Set when the send went as raw `input` frames on a host with `input_id`. Each frame's
   * id is this and its step, so a resend repeats them. */
  inputBase?: string;
  /** What the host last said of a compose send. Unset until its receipt arrives. */
  receipt?: ComposeReceipt;
}

const held = $state<Record<string, PendingSend[]>>({});
// A prompt resolves one send, so two sends of the same words stay two.
const claimed = new Set<string>();
const timers = new Map<number, ReturnType<typeof setTimeout>>();
let nextId = 1;

export const pendingFor = (key: string): readonly PendingSend[] => held[key] ?? [];

/** A shorter wait reads as sent at once, and says nothing. */
export const WAITED_MS = 10_000;
// A send that waited, under the prompt that took it, to say when it landed.
const landed = $state<Record<string, { at: number; waited: number }>>({});
export const landedFor = (key: string, prompt: string): { at: number; waited: number } | undefined => landed[`${key}|${prompt}`];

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
  // A "!" line is recorded as its command inside shell-mode tags.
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

/** The words an entry shows. A send with none names what it carried. */
export function shownText(send: Pick<PendingSend, "text" | "images"> & { paths?: string[] }): string {
  if (send.text) return send.text;
  const pictures = (send.paths ?? []).every(isImagePath);
  if (send.images === 1) return pictures ? "An image sent" : "A file sent";
  return `${send.images} ${pictures ? "images" : "files"} sent`;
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

export function notePending(key: string, text: string, at = Date.now(), images = 0, paths: string[] = [], sendId?: string, inputBase?: string): number {
  const id = nextId++;
  held[key] = [...(held[key] ?? []), { id, text, images, paths, at, state: "pending", ...(sendId ? { sendId } : {}), ...(inputBase ? { inputBase } : {}) }];
  arm(key, id);
  return id;
}

/** A dropped send tried again: the same entry, waiting once more. It keeps its send id,
 * so a host that holds it types nothing. One the host failed gets a new id. */
export function retrySend(id: number): PendingSend | undefined {
  for (const key of Object.keys(held)) {
    const send = held[key]?.find((one) => one.id === id);
    if (!send) continue;
    if (send.sendId && send.state === "failed") send.sendId = newSendId();
    send.receipt = undefined;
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
    // A compose send is judged by its receipt, not by when input went.
    if (send.sendId || send.at < since - PRESS_SLACK_MS || send.state === "dropped") continue;
    clearTimeout(timers.get(send.id));
    timers.delete(send.id);
    send.state = "dropped";
  }
}

/** The host's receipt for a compose send, or its word that the send settled. A receipt
 * ends "not confirmed": the host holds it whatever the link did after. */
export function noteReceipt(key: string, sendId: string, receipt: ComposeReceipt): void {
  const send = held[key]?.find((one) => one.sendId === sendId);
  if (!send) return;
  send.receipt = receipt;
  if (receipt.state === "failed") {
    clearTimeout(timers.get(send.id));
    timers.delete(send.id);
    send.state = "failed";
    return;
  }
  send.state = "pending";
  // Behind a card the host types it when the card is answered, so waiting is not a fault.
  if (receipt.state === "held") {
    clearTimeout(timers.get(send.id));
    timers.delete(send.id);
  } else arm(key, send.id);
}

/** The link died before the host's receipt, so the host may not hold this send. */
export function markLost(key: string, sendId: string): void {
  const send = held[key]?.find((one) => one.sendId === sendId);
  if (!send || send.receipt) return;
  clearTimeout(timers.get(send.id));
  timers.delete(send.id);
  send.state = "dropped";
}

// Words a person took back from a dropped send, for the seat's composer to pick up.
const returned = $state<Record<string, string>>({});

// The send id of each dropped compose send whose words went back, by seat then words.
// The host may have typed it from the dead link, so an unchanged resend repeats the id.
const putBackIds = new Map<string, Map<string, string>>();
const PUT_BACK_IDS_KEPT = 16;

/** Takes the send out of the transcript and hands its words to the composer. */
export function putBack(id: number): void {
  for (const key of Object.keys(held)) {
    const send = held[key]?.find((one) => one.id === id);
    if (!send) continue;
    if (send.text) returned[key] = returned[key] ? `${returned[key]}\n${send.text}` : send.text;
    const kept = send.sendId ?? send.inputBase;
    if (kept && send.state === "dropped" && send.text.trim() && send.paths.length === 0) {
      const ids = putBackIds.get(key) ?? new Map<string, string>();
      ids.set(send.text.trim(), kept);
      if (ids.size > PUT_BACK_IDS_KEPT) ids.delete(ids.keys().next().value as string);
      putBackIds.set(key, ids);
    }
    drop(key, new Set([id]));
  }
}

/** The id a put-back send went under, once, for unchanged words with no file (COI-4880).
 * The host types a repeated id once. Edited words are a new message. */
export function reuseSendId(key: string, words: string, paths: readonly string[]): string | undefined {
  const ids = putBackIds.get(key);
  const sendId = paths.length === 0 ? ids?.get(words.trim()) : undefined;
  if (sendId) ids?.delete(words.trim());
  return sendId;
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
    const at = hit.at !== undefined && hit.at >= send.at ? hit.at : Date.now();
    if (at - send.at >= WAITED_MS) landed[`${key}|${hit.id}`] = { at, waited: at - send.at };
  }
  if (done.size) drop(key, done);
  return done.size;
}
