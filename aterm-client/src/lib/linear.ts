// The Linear records a host lists, reads, comments on and moves, and the words for each
// way that can fail. references/linear-records.md is the daemon's side, and this file
// follows it: it never extends the frames.

export type LinearState = "ok" | "not_found" | "no_access" | "unavailable";

export interface LinearStatus {
  name: string;
  type: string;
}

export interface LinearRow {
  key: string;
  title: string;
  url: string;
  status: LinearStatus;
  assignee?: string;
  /** Epoch milliseconds of its last activity, when the host said. */
  updated?: number;
}

export interface LinearComment {
  id: string;
  author?: string;
  created?: number;
  body: string;
}

export interface LinearRecord extends LinearRow {
  description: string;
  parent?: { key: string; title: string };
  children: { key: string; title: string; status: LinearStatus }[];
  comments: LinearComment[];
  /** The record's team's statuses in workflow order. The client names none itself. */
  nextStatuses: LinearStatus[];
}

export interface LinearListing {
  state: LinearState;
  records: LinearRow[];
  /** There were more than the host sent. */
  more: boolean;
}

export interface LinearRead {
  state: LinearState;
  record?: LinearRecord;
  /** The description or children were cut, so the record's own page holds the rest. */
  more: boolean;
  /** Comments were cut. The first 30 come, oldest first. */
  moreComments: boolean;
}

export interface LinearPosted {
  state: LinearState;
  comment?: { id: string; created?: number; body: string };
}

export interface LinearMoved {
  state: LinearState;
  status?: LinearStatus;
}

export interface LinearChannel {
  /** The host's welcome listed `linear-write`: the reply and status controls show. */
  readonly write: boolean;
  list(): Promise<LinearListing>;
  record(key: string): Promise<LinearRead>;
  comment(key: string, body: string): Promise<LinearPosted>;
  status(key: string, to: string): Promise<LinearMoved>;
}

/** `welcome.features` names these: the tab needs the first, the controls the second. */
export const LINEAR_RECORDS_FEATURE = "linear-records";
export const LINEAR_WRITE_FEATURE = "linear-write";

/** The reasons the host gives for refusing one of these frames, and what each says. */
const REFUSALS: Record<string, string> = {
  passkey_required: "This device is locked. Unlock it, then try again.",
  session_descendant: "This window was started by an agent session, so it can read Linear but not change it. Open Treehouse in a window you started yourself.",
  not_configured: "This host has no Linear sign-in yet.",
  read_only: "This host can read Linear but is not set up to change it.",
  unknown_status: "That status is not one this record's team has. Reload the record and pick again.",
};

/** The reasons a Linear frame can be refused with. Any other error is no refusal. */
export const LINEAR_REASONS: ReadonlySet<string> = new Set(Object.keys(REFUSALS));

/** The host refused a Linear frame, with the reason it named. */
export class LinearRefused extends Error {
  constructor(
    readonly reason: string,
    message?: string,
  ) {
    super(message ?? refusalWords(reason));
  }
}

export function refusalWords(reason: string | undefined): string {
  return (reason && REFUSALS[reason]) || "The host would not do that with Linear.";
}

/** What a reply that carried no data says, for each state it can name. */
export function stateWords(state: LinearState, what: "list" | "record" | "write"): string {
  if (state === "not_found") return what === "list" ? "Linear has no such list." : "Linear has no record by that name.";
  if (state === "no_access") return what === "list" ? "This host's Linear sign-in is not allowed to list these records." : "This host's Linear sign-in is not allowed to see that record.";
  return what === "write" ? "Linear did not answer, so nothing changed. Try again in a minute." : "Linear is not answering right now. Try again in a minute.";
}

/** Any error a request ends in, as a sentence. A refusal carries the reason's own. */
export function failureWords(error: unknown): string {
  return error instanceof Error && error.message ? error.message : "The host did not answer.";
}

const STATES: readonly unknown[] = ["ok", "not_found", "no_access", "unavailable"];

const record = (raw: unknown): Record<string, unknown> => (raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {});
const text = (raw: unknown): string | undefined => (typeof raw === "string" && raw !== "" ? raw : undefined);
const when = (raw: unknown): number | undefined => {
  const at = typeof raw === "string" ? Date.parse(raw) : NaN;
  return Number.isFinite(at) ? at : undefined;
};

/** A reply's state. A word the client does not know reads as `unavailable`. */
function stateOf(raw: Record<string, unknown>): LinearState {
  return STATES.includes(raw.state) ? (raw.state as LinearState) : "unavailable";
}

function statusOf(raw: unknown): LinearStatus {
  const { name, type } = record(raw);
  return { name: text(name) ?? "Unknown", type: text(type) ?? "" };
}

function rowOf(raw: unknown): LinearRow | null {
  const each = record(raw);
  const key = text(each.key);
  if (!key) return null;
  const row: LinearRow = { key, title: text(each.title) ?? key, url: text(each.url) ?? "", status: statusOf(each.status) };
  const assignee = text(each.assignee);
  if (assignee) row.assignee = assignee;
  const updated = when(each.updated);
  if (updated !== undefined) row.updated = updated;
  return row;
}

const list = (raw: unknown): unknown[] => (Array.isArray(raw) ? raw : []);

/** A record's address, only if it is a web one: the host's words are someone else's. */
export function safeUrl(raw: string): string {
  try {
    const url = new URL(raw);
    return url.protocol === "https:" || url.protocol === "http:" ? url.href : "";
  } catch {
    return "";
  }
}

export function decodeListing(raw: unknown): LinearListing {
  const each = record(raw);
  const state = stateOf(each);
  if (state !== "ok") return { state, records: [], more: false };
  return { state, records: list(each.records).flatMap((one) => rowOf(one) ?? []), more: each.more === true };
}

function recordOf(raw: unknown): LinearRecord | null {
  const row = rowOf(raw);
  if (!row) return null;
  const each = record(raw);
  const parent = record(each.parent);
  const found: LinearRecord = {
    ...row,
    description: typeof each.description === "string" ? each.description : "",
    children: list(each.children).flatMap((child) => {
      const one = record(child);
      const key = text(one.key);
      return key ? [{ key, title: text(one.title) ?? key, status: statusOf(one.status) }] : [];
    }),
    comments: list(each.comments).flatMap((comment) => {
      const one = record(comment);
      const body = typeof one.body === "string" ? one.body : "";
      const id = text(one.id);
      if (!id) return [];
      const made: LinearComment = { id, body };
      const author = text(one.author);
      if (author) made.author = author;
      const created = when(one.created);
      if (created !== undefined) made.created = created;
      return [made];
    }),
    nextStatuses: list(each.next_statuses).flatMap((status) => (text(record(status).name) ? [statusOf(status)] : [])),
  };
  const parentKey = text(parent.key);
  if (parentKey) found.parent = { key: parentKey, title: text(parent.title) ?? parentKey };
  return found;
}

export function decodeRead(raw: unknown): LinearRead {
  const each = record(raw);
  const state = stateOf(each);
  const found = state === "ok" ? recordOf(each.record) : null;
  // An `ok` with no record has nothing to draw, so it reads as the host not answering.
  if (!found) return { state: state === "ok" ? "unavailable" : state, more: false, moreComments: false };
  return { state, record: found, more: each.more === true, moreComments: each.more_comments === true };
}

export function decodePosted(raw: unknown): LinearPosted {
  const each = record(raw);
  const state = stateOf(each);
  const comment = record(each.comment);
  const id = text(comment.id);
  if (state !== "ok" || !id) return { state: state === "ok" ? "unavailable" : state };
  const posted: NonNullable<LinearPosted["comment"]> = { id, body: typeof comment.body === "string" ? comment.body : "" };
  const created = when(comment.created);
  if (created !== undefined) posted.created = created;
  return { state, comment: posted };
}

export function decodeMoved(raw: unknown): LinearMoved {
  const each = record(raw);
  const state = stateOf(each);
  if (state !== "ok" || !text(record(each.status).name)) return { state: state === "ok" ? "unavailable" : state };
  return { state, status: statusOf(each.status) };
}
