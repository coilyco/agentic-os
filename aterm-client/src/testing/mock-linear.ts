// What a daemon with a Linear sign-in answers, scripted from the reference page
// (references/linear-records.md): the same frames, the same nesting under `linear`.
// It keeps its own records, so a comment or a status change shows on the next read.

import { decodeListing, decodeMoved, decodePosted, decodeRead, LinearRefused, type LinearChannel } from "../lib/linear.ts";

export interface MockLinearStatus {
  name: string;
  type: string;
}

export interface MockLinearRecord {
  key: string;
  title: string;
  status: MockLinearStatus;
  description?: string;
  assignee?: string;
  updated?: string;
  parent?: { key: string; title: string };
  children?: { key: string; title: string; status: MockLinearStatus }[];
  comments?: { id: string; author: string; created: string; body: string }[];
  /** The record's team's statuses. `next_statuses` is these less the one it is in. */
  team?: MockLinearStatus[];
  more?: boolean;
  moreComments?: boolean;
}

export interface MockLinear {
  /** `linear-write` is offered, and the writes are taken. */
  write?: boolean;
  records: MockLinearRecord[];
  /** Every `linear_*` frame is refused with this reason, until set to null. */
  refuse?: string | null;
  /** Every read answers this state with no data. */
  state?: "no_access" | "unavailable";
}

export const TEAM: MockLinearStatus[] = [
  { name: "Todo", type: "unstarted" },
  { name: "In Progress", type: "started" },
  { name: "Done", type: "completed" },
  { name: "Canceled", type: "canceled" },
];

export type LinearReply = { reply: Record<string, unknown> } | { refusal: { reason: string; error: string } };

const rowOf = (record: MockLinearRecord) => ({ key: record.key, title: record.title, url: `https://linear.example/issue/${record.key}`, status: record.status, ...(record.assignee ? { assignee: record.assignee } : {}), ...(record.updated ? { updated: record.updated } : {}) });

export function linearReply(linear: MockLinear, frame: Record<string, unknown>): LinearReply {
  if (linear.refuse) return { refusal: { reason: linear.refuse, error: `refused: ${linear.refuse}` } };
  const type = String(frame.type);
  const nest = (body: Record<string, unknown>): LinearReply => ({ reply: { type, id: frame.id, linear: body } });
  if (linear.state) return nest({ state: linear.state });
  if (type === "linear_list") {
    const waiting = linear.records.filter((record) => !["completed", "canceled", "duplicate"].includes(record.status.type));
    return nest({ state: "ok", records: waiting.map(rowOf) });
  }
  const record = linear.records.find((each) => each.key === frame.key);
  if (!record) return nest({ state: "not_found" });
  if (type === "linear_record") {
    const next = (record.team ?? TEAM).filter((status) => status.name !== record.status.name && status.type !== "duplicate");
    return nest({
      state: "ok",
      ...(record.more || record.moreComments ? { more: record.more === true, more_comments: record.moreComments === true } : {}),
      record: { ...rowOf(record), description: record.description ?? "", ...(record.parent ? { parent: record.parent } : {}), children: record.children ?? [], comments: record.comments ?? [], next_statuses: next },
    });
  }
  if (!linear.write) return { refusal: { reason: "read_only", error: "this host's linear sign-in cannot write" } };
  if (type === "linear_comment") {
    const comment = { id: `c${(record.comments?.length ?? 0) + 1}`, author: "Kai", created: new Date().toISOString(), body: String(frame.body) };
    record.comments = [...(record.comments ?? []), comment];
    return nest({ state: "ok", comment: { id: comment.id, created: comment.created, body: comment.body } });
  }
  const to = (record.team ?? TEAM).find((status) => status.name === frame.to);
  if (!to) return { refusal: { reason: "unknown_status", error: `no status ${String(frame.to)}` } };
  record.status = to;
  return nest({ state: "ok", status: to });
}

/** The channel a daemon with this sign-in gives a client, with no socket. */
export function mockLinearChannel(linear: MockLinear, delayMs = 250): LinearChannel {
  const ask = async (frame: Record<string, unknown>): Promise<unknown> => {
    await new Promise((done) => setTimeout(done, delayMs));
    const answer = linearReply(linear, frame);
    if ("refusal" in answer) throw new LinearRefused(answer.refusal.reason);
    return answer.reply.linear;
  };
  return {
    write: linear.write === true,
    list: async () => decodeListing(await ask({ type: "linear_list", list: "waiting" })),
    record: async (key) => decodeRead(await ask({ type: "linear_record", key })),
    comment: async (key, body) => decodePosted(await ask({ type: "linear_comment", key, body })),
    status: async (key, to) => decodeMoved(await ask({ type: "linear_status", key, to })),
  };
}

const LONG = "A title long enough that it has to wrap on a phone, with an unbroken-address-https://example.com/a/very/long/address/that/has/to/wrap/on/a/narrow/screen and more words after it";

/** The dev Mock host's records at `?linear`, `=read`, `=empty` or `=down`. */
export function demoLinear(search: string): MockLinear | null {
  const flag = new URLSearchParams(search).get("linear");
  if (flag === null) return null;
  if (flag === "empty") return { write: true, records: [] };
  if (flag === "down") return { write: true, records: [], state: "unavailable" };
  const comment = (id: string, body: string) => ({ id, author: "Hopeful Imp", created: new Date(Date.now() - Number(id.slice(1)) * 600_000).toISOString(), body });
  return {
    write: flag !== "read",
    records: [
      { key: "COI-5984", title: LONG, status: { name: "In Progress", type: "started" }, updated: new Date(Date.now() - 120_000).toISOString(), description: `Which **label** counts as waiting?\n\n* the first thing\n* the second thing\n\n\`\`\`\njust aterm-client-gate --a-flag-long-enough-to-scroll-sideways-on-a-phone\n\`\`\`\n\nSee https://example.com/a/very/long/address/that/has/to/wrap/on/a/phone`, parent: { key: "COI-4496", title: "Replace app slices with Treehouse" }, children: [{ key: "COI-5988", title: "Daemon frames", status: { name: "Done", type: "completed" } }], comments: [comment("c9", "Oldest first."), comment("c8", "Then this one, which is long enough to wrap onto a second and a third line on a narrow screen so the row has to grow."), comment("c7", "Newest last.")], more: true, moreComments: true },
      { key: "COI-6001", title: "Pick a colour", status: { name: "Todo", type: "unstarted" }, updated: new Date(Date.now() - 3_600_000).toISOString() },
      { key: "COI-6002", title: "A record with nothing in it", status: { name: "Todo", type: "unstarted" } },
    ],
  };
}
