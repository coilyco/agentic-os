// A seat's widget, `treehouse.widget.v1`: what the daemon sends, decoded,
// and what a tile draws from it. references/widgets.md holds the rules Android matches.

export const WIDGET_FORMAT = "treehouse.widget.v1";
export const MAX_BLOCKS = 8;
export const MAX_ROWS = 8;
export const MAX_VALUE = 200;
/** What a binding draws when its path holds nothing printable. */
export const MISSING = "-";

export type WidgetBlock =
  | { type: "stat"; label: string; value: string }
  | { type: "text"; text: string }
  | { type: "rows"; each: string; title: string; detail: string; max: number }
  | { type: "progress"; label: string; value: string; of: string };

export interface Widget {
  id: string;
  title: string;
  /** Who fills it: a seat, or the daemon from an address or a read-only tool. */
  source: "push" | "url" | "mcp";
  /** The refresh interval in milliseconds, absent when the widget names none. */
  every?: number;
  blocks: WidgetBlock[];
  /** False for another format, or when no block is one this build knows. */
  supported: boolean;
  link?: string;
  data?: unknown;
  dataAt?: number;
  failedAt?: number;
  /** The daemon's reason word for the last failed read, or "". */
  error: string;
  /** The seat that made it, which may have ended. */
  session: string;
  seatEnded: boolean;
  /** Written by the daemon itself, so no seat owns it and a remove is refused. */
  builtin: boolean;
}

export type DrawnBlock =
  | { type: "stat"; label: string; value: string }
  | { type: "text"; text: string }
  | { type: "rows"; rows: { title: string; detail: string }[]; more: number }
  | { type: "progress"; label: string; value: string; of: string; fraction: number | null };

export interface WidgetStatus {
  tone: "ok" | "waiting" | "warn";
  words: string;
}

type Fields = Record<string, unknown>;

const record = (raw: unknown): Fields => (raw && typeof raw === "object" && !Array.isArray(raw) ? (raw as Fields) : {});

/** One line of someone else's words: no control or direction characters, and capped. */
function clean(text: string): string {
  const line = text.replace(/[\p{Cc}‎‏‪-‮⁦-⁩]+/gu, " ").trim();
  const points = Array.from(line);
  return points.length > MAX_VALUE ? `${points.slice(0, MAX_VALUE - 1).join("")}…` : line;
}

const word = (raw: unknown): string => (typeof raw === "string" ? clean(raw) : "");

/** `a.b` walked through own keys only, and `.` for the value itself. */
function at(data: unknown, path: string): unknown {
  if (path === ".") return data;
  let value = data;
  for (const key of path.split(".")) {
    const fields = record(value);
    if (!Object.hasOwn(fields, key)) return undefined;
    value = fields[key];
  }
  return value;
}

function printable(value: unknown): string {
  if (typeof value === "string") return clean(value) || MISSING;
  if (typeof value === "number" && Number.isFinite(value)) return String(value);
  if (typeof value === "boolean") return value ? "yes" : "no";
  return MISSING;
}

/** `template` with each `{path}` filled from `data`. There are no expressions. */
export function bind(template: string, data: unknown): string {
  return clean(template.replace(/\{([A-Za-z0-9_.-]+)\}/g, (_, path: string) => printable(at(data, path))));
}

/** `15m` or `24h` in milliseconds. */
function interval(raw: unknown): number | undefined {
  const match = typeof raw === "string" ? /^([1-9]\d{0,3})([mh])$/.exec(raw) : null;
  return match ? Number(match[1]) * (match[2] === "h" ? 3_600_000 : 60_000) : undefined;
}

function instant(raw: unknown): number | undefined {
  const time = typeof raw === "string" && raw ? Date.parse(raw) : NaN;
  return Number.isNaN(time) ? undefined : time;
}

/** An https address with no name or password in it, the only kind a tap opens. */
function safeLink(raw: unknown): string | undefined {
  if (typeof raw !== "string") return undefined;
  try {
    const url = new URL(raw);
    return url.protocol === "https:" && !url.username && !url.password ? url.href : undefined;
  } catch {
    return undefined;
  }
}

function block(raw: unknown): WidgetBlock | null {
  const each = record(raw);
  switch (each.type) {
    case "stat":
      return { type: "stat", label: word(each.label), value: word(each.value) };
    case "text":
      return { type: "text", text: word(each.text) };
    case "rows": {
      const max = Number.isInteger(each.max) && (each.max as number) > 0 ? Math.min(each.max as number, MAX_ROWS) : MAX_ROWS;
      return { type: "rows", each: word(each.each), title: word(each.title), detail: word(each.detail), max };
    }
    case "progress":
      return { type: "progress", label: word(each.label), value: word(each.value), of: word(each.of) };
    default:
      return null;
  }
}

/** One entry of the `widgets` frame, or null when it has no id to hold it by. */
export function decodeWidget(raw: unknown): Widget | null {
  const each = record(raw);
  if (typeof each.id !== "string" || !each.id) return null;
  const definition = record(each.definition);
  const kind = record(definition.source).kind;
  const source = kind === "url" || kind === "mcp" ? kind : "push";
  const known = definition.format === WIDGET_FORMAT && Array.isArray(definition.blocks);
  const blocks = known ? (definition.blocks as unknown[]).slice(0, MAX_BLOCKS).map(block).filter((it) => it !== null) : [];
  return {
    id: each.id,
    title: word(definition.title) || "Widget",
    source,
    every: interval(definition.every),
    blocks,
    supported: blocks.length > 0,
    link: safeLink(definition.link),
    data: each.data,
    dataAt: instant(each.data_at),
    failedAt: instant(each.failed_at),
    error: word(each.error),
    session: word(each.session),
    seatEnded: each.seat_ended === true,
    builtin: each.builtin === true,
  };
}

export function decodeWidgets(raw: unknown): Widget[] {
  return Array.isArray(raw) ? raw.map(decodeWidget).filter((it) => it !== null) : [];
}

function drawn(each: WidgetBlock, data: unknown): DrawnBlock {
  switch (each.type) {
    case "stat":
      return { type: "stat", label: each.label, value: bind(each.value, data) };
    case "text":
      return { type: "text", text: bind(each.text, data) };
    case "rows": {
      const found = at(data, each.each);
      const list = Array.isArray(found) ? found : [];
      const rows = list.slice(0, each.max).map((item) => ({ title: bind(each.title, item), detail: bind(each.detail, item) }));
      return { type: "rows", rows, more: list.length - rows.length };
    }
    case "progress": {
      const value = bind(each.value, data);
      const of = bind(each.of, data);
      const [top, bottom] = [Number(value), Number(of)];
      const fraction = Number.isFinite(top) && bottom > 0 && Number.isFinite(bottom) ? Math.min(1, Math.max(0, top / bottom)) : null;
      return { type: "progress", label: each.label, value, of, fraction };
    }
  }
}

/** What the tile draws. Nothing until first data, so no tile shows a wall of dashes. */
export function drawWidget(widget: Widget): DrawnBlock[] {
  return widget.dataAt === undefined ? [] : widget.blocks.map((each) => drawn(each, widget.data));
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** `14:05` today, `Dec 12 14:05` on any other day, in the device's own time. */
function stamp(time: number, now: number, dated: boolean): string {
  const then = new Date(time);
  const clock = `${String(then.getHours()).padStart(2, "0")}:${String(then.getMinutes()).padStart(2, "0")}`;
  return !dated && then.toDateString() === new Date(now).toDateString() ? clock : `${MONTHS[then.getMonth()]} ${then.getDate()} ${clock}`;
}

// The reasons a retry will not fix get their own words.
const TROUBLE: Record<string, string> = { not_allowed: "Not allowed to update", off: "Updates are off on this host" };

/** The line under a tile, worst state first. */
export function widgetStatus(widget: Widget, now: number, dated = false): WidgetStatus {
  if (!widget.supported) return { tone: "warn", words: "This widget needs a newer Treehouse" };
  const failed = widget.failedAt !== undefined && widget.failedAt > (widget.dataAt ?? -Infinity);
  // Only a seat writes pushed data, so its end stops only a push widget.
  const orphaned = widget.seatEnded && widget.source === "push";
  const trouble = Object.hasOwn(TROUBLE, widget.error) ? TROUBLE[widget.error] : "Could not update";
  if (widget.dataAt === undefined) {
    if (failed) return { tone: "warn", words: `${trouble} // no data yet` };
    if (orphaned) return { tone: "warn", words: "Seat ended // no data arrived" };
    return { tone: "waiting", words: "Waiting for first data" };
  }
  const asOf = `as of ${stamp(widget.dataAt, now, dated)}`;
  if (failed) return { tone: "warn", words: `${trouble} // ${asOf}` };
  if (orphaned) return { tone: "warn", words: `Seat ended, no new data // ${asOf}` };
  if (widget.every !== undefined && now - widget.dataAt > 2 * widget.every) return { tone: "warn", words: `Old // ${asOf}` };
  return { tone: "ok", words: asOf };
}
