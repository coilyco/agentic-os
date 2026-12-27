// A seat's transcript, read by the daemon from its harness's files (COI-3532).
// The client only reads it. See the transcript reference in the aterm-client skill.
import { isSend, sendTarget } from "./direction";
import { parseShown, type Shown } from "./media";
import { pageShown, type PageShown } from "./page-shown";

export type Level = "focus" | "default" | "verbose";
export const LEVELS: readonly Level[] = ["focus", "default", "verbose"];

export type ToolClass = "shell" | "edit" | "read" | "search" | "mcp" | "other";
const TOOL_CLASSES: readonly string[] = ["shell", "edit", "read", "search", "mcp", "other"];

export interface ToolStep {
  name: string;
  class: ToolClass;
  /** One line from the daemon, with an edit's counts. Focus shows only this. */
  summary: string;
  /** A shell command as typed, where the summary dropped a cd. Verbose shows it. */
  fullSummary?: string;
  /** The whole result, which the client cuts for Default. */
  output?: string;
  ok?: boolean;
  outputBytes?: number;
  /** The daemon cut the output at its own cap. */
  truncated?: boolean;
  /** An edit's counts. The patch text is never sent. */
  diff?: { files: number; added: number; removed: number };
}

export interface TranscriptItem {
  id: string;
  /** A prompt is the person's turn. A peer is another seat's message. */
  kind: "prompt" | "peer" | "reply" | "tool" | "note";
  text?: string;
  /** Epoch milliseconds, when the harness wrote it. */
  at?: number;
  /** Peer items: when it was sent, and the daemon's late mark (COI-4919). */
  sentAt?: number;
  late?: boolean;
  model?: string;
  /** For a reply: the turn ended on it. */
  complete?: boolean;
  /** The host cut the text at its own cap. */
  truncated?: boolean;
  /** For a peer item: who sent it. */
  from?: { role: string; identity: string };
  /** The peer item this one answers, when the daemon can tell. */
  for?: string;
  /** A peer landed mid-turn, so this may also continue the person's own task. */
  shared?: boolean;
  tool?: ToolStep;
}

export interface TranscriptReply {
  session: string;
  reader: string;
  items: TranscriptItem[];
  /** Opaque. Sent back to ask for what was written since. */
  cursor: string;
  /** Sent back as `before` to ask for the page before the first item here. */
  older?: string;
  /** Older items exist, before the first one here. */
  more: boolean;
  updatedAt?: number;
}

/** Why a seat has no transcript, in the words the view says. */
export const REFUSALS: Record<string, string> = {
  no_transcript: "This seat keeps no transcript Treehouse can read.",
  ambiguous: "More than one seat shares this seat's folder, so its transcript cannot be told apart.",
  unreadable_format: "This seat's transcript is in a format Treehouse does not read yet.",
  unsupported_harness: "This seat's program keeps no transcript Treehouse reads.",
  passkey_required: "This device must be unlocked before it can read a transcript. It can read the screen.",
  bad_cursor: "The transcript moved on while it was being read.",
};

/** Refusals that asking again cannot change. Any other can clear. */
const FINAL_REFUSALS = new Set(["unreadable_format", "unsupported_harness"]);

export function mayClear(reason: string): boolean {
  return !FINAL_REFUSALS.has(reason);
}

/** The host refused a transcript read, with the reason it named. */
export class TranscriptRefused extends Error {
  constructor(readonly reason: string) {
    super(refusalText(reason));
  }
}

export function refusalText(reason: string | undefined): string {
  return (reason && REFUSALS[reason]) || "The host would not send this seat's transcript.";
}

const str = (value: unknown): string | undefined => (typeof value === "string" && value !== "" ? value : undefined);
const num = (value: unknown): number | undefined => (typeof value === "number" && Number.isFinite(value) ? value : undefined);
const stamp = (value: unknown): number | undefined => {
  const at = typeof value === "string" ? Date.parse(value) : NaN;
  return Number.isFinite(at) ? at : undefined;
};

// Claude Code takes a multi-line or long send as a paste, and its transcript keeps the
// words between these tags (COI-3909). The person typed the words, never the tags.
const PASTED_TAG = /<\/?pasted_content(?:\s+id="[^"]*")?\s*>/g;

/** A prompt's words without the harness's paste wrapping. */
export function unwrapPasted(text: string): string {
  return text.includes("pasted_content") ? text.replace(PASTED_TAG, "").replace(/\n{3,}/g, "\n\n").trim() : text;
}

// A "!" line is recorded as user entries holding these tags, not as its words (COI-4149).
// The daemon passes them through as prompts.
const BASH_TAG = /<bash-(input|stdout|stderr)>([\s\S]*?)<\/bash-\1>/g;

/** What a shell-mode prompt holds: the command, or its output, or both in one entry. */
export interface Bash {
  command?: string;
  stdout?: string;
  stderr?: string;
}

/** The shell-mode shape of a prompt's text, or undefined for words a person typed. */
export function parseBash(text: string): Bash | undefined {
  const out: Bash = {};
  const rest = text.replace(BASH_TAG, (_all, tag: string, body: string) => {
    if (tag === "input") out.command = body.trim();
    else out[tag === "stdout" ? "stdout" : "stderr"] = body.replace(/\n+$/, "");
    return "";
  });
  return rest.trim() === "" && (out.command !== undefined || out.stdout !== undefined || out.stderr !== undefined) ? out : undefined;
}

/** One item off the wire. Anything that is not an item is dropped. */
export function decodeItem(raw: unknown): TranscriptItem | null {
  if (typeof raw !== "object" || raw === null) return null;
  const item = raw as Record<string, unknown>;
  const id = str(item.id);
  const kind = item.kind;
  if (!id || (kind !== "prompt" && kind !== "peer" && kind !== "reply" && kind !== "tool" && kind !== "note")) return null;
  const tool = typeof item.tool === "object" && item.tool !== null ? (item.tool as Record<string, unknown>) : undefined;
  const name = tool && str(tool.name);
  const diff = tool && typeof tool.diff === "object" && tool.diff !== null ? (tool.diff as Record<string, unknown>) : undefined;
  const from = typeof item.from === "object" && item.from !== null ? (item.from as Record<string, unknown>) : undefined;
  return {
    id,
    kind,
    ...(str(item.text) ? { text: kind === "prompt" ? unwrapPasted(str(item.text) as string) : str(item.text) } : {}),
    ...(stamp(item.at) !== undefined ? { at: stamp(item.at) } : {}),
    ...(stamp(item.sent_at) !== undefined ? { sentAt: stamp(item.sent_at) } : {}),
    ...(item.late === true ? { late: true } : {}),
    ...(str(item.model) ? { model: str(item.model) } : {}),
    ...(typeof item.complete === "boolean" ? { complete: item.complete } : {}),
    ...(item.truncated === true ? { truncated: true } : {}),
    ...(str(item.for) ? { for: str(item.for) } : {}),
    ...(item.shared === true ? { shared: true } : {}),
    ...(from && str(from.role) && str(from.identity) ? { from: { role: str(from.role) as string, identity: str(from.identity) as string } } : {}),
    ...(tool && name
      ? {
          tool: {
            name,
            class: TOOL_CLASSES.includes(String(tool.class)) ? (tool.class as ToolClass) : "other",
            summary: str(tool.summary) ?? name,
            ...(str(tool.full_summary) ? { fullSummary: str(tool.full_summary) } : {}),
            ...(typeof tool.output === "string" ? { output: tool.output } : {}),
            ...(typeof tool.ok === "boolean" ? { ok: tool.ok } : {}),
            ...(num(tool.output_bytes) !== undefined ? { outputBytes: num(tool.output_bytes) } : {}),
            ...(tool.truncated === true ? { truncated: true } : {}),
            ...(diff && num(diff.files) !== undefined && num(diff.added) !== undefined && num(diff.removed) !== undefined
              ? { diff: { files: num(diff.files) as number, added: num(diff.added) as number, removed: num(diff.removed) as number } }
              : {}),
          },
        }
      : {}),
  };
}

export function decodeReply(session: string, frame: Record<string, unknown>): TranscriptReply {
  const items = Array.isArray(frame.items) ? frame.items.map(decodeItem).filter((item): item is TranscriptItem => item !== null) : [];
  return {
    session,
    reader: str(frame.reader) ?? "",
    items,
    cursor: str(frame.cursor) ?? "",
    ...(str(frame.older) ? { older: str(frame.older) } : {}),
    more: frame.more === true,
    ...(stamp(frame.updated_at) !== undefined ? { updatedAt: stamp(frame.updated_at) } : {}),
  };
}

/** Joins items by id, so an item that changed replaces in place. */
export function mergeItems(held: readonly TranscriptItem[], next: readonly TranscriptItem[]): TranscriptItem[] {
  const out = [...held];
  const where = new Map(out.map((item, at) => [item.id, at]));
  for (const item of next) {
    const at = where.get(item.id);
    if (at === undefined) {
      where.set(item.id, out.length);
      out.push(item);
    } else out[at] = item;
  }
  return out;
}

// The daemon's stamp on what another seat typed in, `[from <role> <identity>]`, which
// may go on to say when it was sent after a comma (COI-4919).
const STAMP = /^\[from (\S+) ([^\]\n,]+)(?:,[^\]\n]*)?\]\s*/;

/** Another seat's message: who sent it, and its words without the stamp (COI-4091). */
export function peerMessage(item: TranscriptItem): { from?: { role: string; identity: string }; text: string } {
  const text = item.text ?? "";
  const stamp = STAMP.exec(text);
  const from = item.from ?? (stamp ? { role: stamp[1]!, identity: stamp[2]!.trim() } : undefined);
  return { ...(from ? { from } : {}), text: stamp ? text.slice(stamp[0].length) : text };
}

/** The peer message a shared item may answer. */
export interface PeerRef {
  id: string;
  from?: { role: string; identity: string };
  text?: string;
}

/** A model's own reasoning, which some harnesses write into a reply as `<think>`. */
export function withoutThinking(text: string): string {
  return text.replace(/<think>[\s\S]*?(<\/think>|$)/g, "").trim();
}

/** When a row's words were sent, where the daemon says, and its late mark. */
type Sent = { sentAt?: number; late?: boolean };

const sentOf = (item: Sent): Sent => ({ ...(item.sentAt ? { sentAt: item.sentAt } : {}), ...(item.late ? { late: true } : {}) });

/** A row the view draws. */
export type Row =
  | ({ key: string; kind: "prompt" | "reply" | "note"; text: string; at?: number; model?: string; cut: boolean } & Sent)
  | ({ key: string; kind: "peer"; text: string; from?: { role: string; identity: string }; at?: number; cut: boolean } & Sent)
  | ({ key: string; kind: "shell"; command?: string; lines: string[]; errors: string[]; hidden: number; at?: number; cut: boolean } & Sent)
  | { key: string; kind: "tool"; name: string; summary: string; lines: string[]; hidden: number; ok: boolean | undefined; cut: boolean; at?: number; command?: string; shown?: Shown; page?: PageShown; send?: { to?: string } };

/** Lines of a result Default shows before saying how many more there are. */
export const DEFAULT_OUTPUT_LINES = 3;

/** A prompt opens a turn unless it is only a shell line's output. */
const opensTurn = (item: TranscriptItem): boolean => {
  const bash = item.text ? parseBash(item.text) : undefined;
  return !bash || bash.command !== undefined;
};

/** A shell line's output as the level shows it. Focus keeps only the command. */
function shellLines(text: string | undefined, level: Level): { shown: string[]; hidden: number } {
  const all = level === "focus" || !text ? [] : text.split("\n");
  const shown = level === "verbose" ? all : all.slice(0, DEFAULT_OUTPUT_LINES);
  return { shown, hidden: all.length - shown.length };
}

// The daemon's shell summary is "Ran <command>". The command alone is the detail.
const shellCommand = (tool: NonNullable<TranscriptItem["tool"]>): string => (tool.fullSummary || tool.summary).replace(/^Ran /, "");

// Focus and Default leave out a reply's `<think>` text. Verbose keeps it.
const replyText = (item: TranscriptItem, level: Level): string => (level === "verbose" ? (item.text ?? "") : withoutThinking(item.text ?? ""));

// Claude Code's viewMode: Focus is a turn's prompt, a line per tool and its final reply.
// Default keeps every reply and a few lines of each result. Verbose keeps everything.
export function rowsFor(items: readonly TranscriptItem[], level: Level, whole?: ReadonlySet<string>): Row[] {
  const rows: Row[] = [];
  const lastReply = new Map<number, string>();
  // Shell lines whose output has arrived, so a second output starts its own entry.
  const answered = new Set<string>();
  let turn = 0;
  const base = level;
  // Another seat's message opens a turn as Kai's prompt does (COI-4091).
  items.forEach((item) => {
    if (item.kind === "peer" || (item.kind === "prompt" && opensTurn(item))) turn += 1;
    else if (item.kind === "reply" && replyText(item, base)) lastReply.set(turn, item.id);
  });
  turn = 0;
  for (const item of items) {
    const level = whole?.has(item.id) ? "verbose" : base;
    if (item.kind === "peer") {
      turn += 1;
      const message = peerMessage(item);
      if (message.text) rows.push({ key: item.id, kind: "peer", text: message.text, cut: item.truncated === true, ...(message.from ? { from: message.from } : {}), ...(item.at ? { at: item.at } : {}), ...sentOf(item) });
    } else if (item.kind === "prompt" && item.text && parseBash(item.text)) {
      const bash = parseBash(item.text) as Bash;
      const last = rows.at(-1);
      // The output is its own entry right after the command, and reads as that command's.
      const into = bash.command === undefined && last?.kind === "shell" && !answered.has(last.key) ? last : undefined;
      if (bash.command !== undefined) turn += 1;
      const shown = into && whole?.has(into.key) ? "verbose" : level;
      const lines = shellLines(bash.stdout, shown);
      const errors = shellLines(bash.stderr, shown);
      const command = into?.command ?? bash.command;
      const at = into?.at ?? item.at;
      const row: Row = {
        key: into?.key ?? item.id,
        kind: "shell",
        ...(command !== undefined ? { command } : {}),
        lines: lines.shown,
        errors: errors.shown,
        hidden: lines.hidden + errors.hidden,
        cut: item.truncated === true || into?.cut === true,
        ...(at ? { at } : {}),
        ...sentOf(into ?? item),
      };
      if (bash.stdout !== undefined || bash.stderr !== undefined) answered.add(row.key);
      if (into) rows[rows.length - 1] = row;
      else rows.push(row);
    } else if (item.kind === "prompt") {
      turn += 1;
      if (item.text) rows.push({ key: item.id, kind: "prompt", text: item.text, cut: item.truncated === true, ...(item.at ? { at: item.at } : {}), ...sentOf(item) });
    } else if (item.kind === "reply") {
      const text = replyText(item, level);
      if (!text) continue;
      if (level === "focus" && lastReply.get(turn) !== item.id) continue;
      rows.push({ key: item.id, kind: "reply", text, cut: item.truncated === true, ...(item.at ? { at: item.at } : {}), ...(item.model ? { model: item.model } : {}) });
    } else if (item.kind === "tool" && item.tool) {
      const all = level === "focus" || !item.tool.output ? [] : item.tool.output.replace(/\n+$/, "").split("\n");
      const shown = level === "verbose" ? all : all.slice(0, DEFAULT_OUTPUT_LINES);
      // A file the step shared shows at every level, Focus included.
      const shared = parseShown(item.tool.output);
      const page = pageShown(item.tool);
      rows.push({
        key: item.id,
        kind: "tool",
        name: item.tool.name,
        // A shell step reads "Shell", and Verbose keeps its command (COI-4093).
        ...(item.tool.class === "shell"
          ? { summary: "Shell", ...(level === "verbose" ? { command: shellCommand(item.tool) } : {}) }
          : { summary: (level === "verbose" && item.tool.fullSummary) || item.tool.summary }),
        lines: shown,
        hidden: all.length - shown.length,
        ok: item.tool.ok,
        cut: item.tool.truncated === true,
        ...(item.at ? { at: item.at } : {}),
        ...(shared ? { shown: shared } : {}),
        ...(page ? { page } : {}),
        // A send to another seat says where it went, once its receipt is in (COI-4168).
        ...(isSend(item.tool) ? { send: { ...(sendTarget(item.tool) ? { to: sendTarget(item.tool) } : {}) } } : {}),
      });
    } else if (item.kind === "note" && level !== "focus" && item.text) {
      rows.push({ key: item.id, kind: "note", text: item.text, cut: item.truncated === true, ...(item.at ? { at: item.at } : {}) });
    }
  }
  return rows;
}

/** An item holding a searched phrase (COI-3797). No `before` means the newest page. */
export interface TranscriptMatch {
  id: string;
  kind: TranscriptItem["kind"];
  at?: number;
  /** Where in the item: its words, a tool's line, or a tool's output. */
  field: "text" | "summary" | "output";
  snippet: string;
  before?: string;
}

export interface TranscriptSearchReply {
  query: string;
  /** Oldest first. The host sends at most its newest 500, and `total` counts them all. */
  matches: TranscriptMatch[];
  total: number;
  /** The file ran past what one read covers, so its oldest part was not searched. */
  partial: boolean;
}

const FIELDS: readonly string[] = ["text", "summary", "output"];

export function decodeSearch(frame: Record<string, unknown>): TranscriptSearchReply {
  const matches: TranscriptMatch[] = [];
  for (const raw of Array.isArray(frame.matches) ? frame.matches : []) {
    if (typeof raw !== "object" || raw === null) continue;
    const match = raw as Record<string, unknown>;
    const id = str(match.id);
    const kind = match.kind;
    if (!id || (kind !== "prompt" && kind !== "peer" && kind !== "reply" && kind !== "tool" && kind !== "note")) continue;
    matches.push({
      id,
      kind,
      field: FIELDS.includes(String(match.field)) ? (match.field as TranscriptMatch["field"]) : "text",
      snippet: typeof match.snippet === "string" ? match.snippet : "",
      ...(stamp(match.at) !== undefined ? { at: stamp(match.at) } : {}),
      ...(str(match.before) ? { before: str(match.before) } : {}),
    });
  }
  return { query: str(frame.query) ?? "", matches, total: Math.max(num(frame.total) ?? 0, matches.length), partial: frame.more === true };
}

/** One seat's part of an every-seat search. `reason` says why it was not searched. */
export interface SeatSearchResult {
  session: string;
  matches: TranscriptMatch[];
  total: number;
  partial: boolean;
  reason?: string;
}

export function decodeEverySeat(frame: Record<string, unknown>): SeatSearchResult[] {
  const out: SeatSearchResult[] = [];
  for (const raw of Array.isArray(frame.seats) ? frame.seats : []) {
    if (typeof raw !== "object" || raw === null) continue;
    const seat = raw as Record<string, unknown>;
    const session = str(seat.session);
    if (!session) continue;
    const one = decodeSearch(seat);
    out.push({ session, matches: one.matches, total: one.total, partial: one.partial, ...(str(seat.reason) ? { reason: str(seat.reason) } : {}) });
  }
  return out;
}
