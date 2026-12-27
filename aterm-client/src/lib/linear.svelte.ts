// The Linear screen's state: the waiting list, the record open under it, and what a
// comment or a status change is doing. Reads go through the host's channel, and a write
// is sent only from a tap. Every answer is checked against the ask that is current, since
// replies can pass each other and a person can leave a record before its answer lands.
import { failureWords, stateWords, type LinearChannel, type LinearRead, type LinearRow } from "./linear";

type Phase = "idle" | "loading" | "ready" | "failed";

export const linear = $state({
  list: { phase: "idle" as Phase, rows: [] as LinearRow[], more: false, words: "" },
  /** The record under the list. Absent until one is tapped. */
  open: null as null | { key: string; phase: Phase; read: LinearRead | null; words: string },
  /** A comment in flight, or the words of the last one that failed. */
  post: { phase: "idle" as "idle" | "posting" | "failed", words: "" },
  /** A status change in flight, the status it moves to, and what the last one said. */
  move: { phase: "idle" as "idle" | "moving" | "failed", to: "", words: "" },
  /** What a finished write says, in a polite live region. */
  done: "",
  /** Unsent comments by record, so Back never costs the words typed. */
  drafts: {} as Record<string, string>,
});

let listAsk = 0;
let recordAsk = 0;

export async function loadList(channel: LinearChannel): Promise<void> {
  const mine = ++listAsk;
  // The rows already on screen stay while a fresh answer is asked for.
  linear.list.phase = linear.list.rows.length ? "ready" : "loading";
  try {
    const got = await channel.list();
    if (mine !== listAsk) return;
    if (got.state === "ok") Object.assign(linear.list, { phase: "ready", rows: got.records, more: got.more, words: "" });
    else Object.assign(linear.list, { phase: "failed", rows: [], more: false, words: stateWords(got.state, "list") });
  } catch (error) {
    if (mine !== listAsk) return;
    Object.assign(linear.list, { phase: "failed", rows: [], more: false, words: failureWords(error) });
  }
}

export async function openRecord(channel: LinearChannel, key: string): Promise<void> {
  const mine = ++recordAsk;
  const same = linear.open?.key === key;
  linear.open = { key, phase: same && linear.open?.read ? "ready" : "loading", read: same ? (linear.open?.read ?? null) : null, words: "" };
  if (!same) {
    linear.post = { phase: "idle", words: "" };
    linear.move = { phase: "idle", to: "", words: "" };
    linear.done = "";
  }
  try {
    const got = await channel.record(key);
    if (mine !== recordAsk) return;
    if (got.state === "ok") linear.open = { key, phase: "ready", read: got, words: "" };
    else linear.open = { key, phase: "failed", read: null, words: stateWords(got.state, "record") };
  } catch (error) {
    if (mine !== recordAsk) return;
    linear.open = { key, phase: "failed", read: null, words: failureWords(error) };
  }
}

export function closeRecord(): void {
  recordAsk++;
  linear.open = null;
}

/** Back to nothing open, as when a host or the whole screen is left. */
export function resetLinear(): void {
  listAsk++;
  recordAsk++;
  linear.list = { phase: "idle", rows: [], more: false, words: "" };
  linear.open = null;
  linear.post = { phase: "idle", words: "" };
  linear.move = { phase: "idle", to: "", words: "" };
  linear.done = "";
}

export async function sendComment(channel: LinearChannel, key: string): Promise<void> {
  const body = (linear.drafts[key] ?? "").trim();
  if (!body || linear.post.phase === "posting") return;
  linear.post = { phase: "posting", words: "" };
  linear.done = "";
  try {
    const got = await channel.comment(key, body);
    if (got.state !== "ok") {
      linear.post = { phase: "failed", words: stateWords(got.state, "write") };
      return;
    }
    delete linear.drafts[key];
    linear.post = { phase: "idle", words: "" };
    linear.done = "Comment posted.";
    // The write dropped the host's held reads, so this read shows the comment.
    if (linear.open?.key === key) await openRecord(channel, key);
  } catch (error) {
    linear.post = { phase: "failed", words: failureWords(error) };
  }
}

export async function moveStatus(channel: LinearChannel, key: string, to: string): Promise<void> {
  if (linear.move.phase === "moving") return;
  linear.move = { phase: "moving", to, words: "" };
  linear.done = "";
  try {
    const got = await channel.status(key, to);
    if (got.state !== "ok" || !got.status) {
      linear.move = { phase: "failed", to, words: stateWords(got.state, "write") };
      return;
    }
    linear.move = { phase: "idle", to: "", words: "" };
    linear.done = `Moved to ${got.status.name}.`;
    if (linear.open?.key === key) await openRecord(channel, key);
    void loadList(channel);
  } catch (error) {
    linear.move = { phase: "failed", to, words: failureWords(error) };
  }
}
