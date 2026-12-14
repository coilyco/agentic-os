// Who a transcript message is addressed to (COI-4168). Each header draws
// `sender -> recipient`, and this module decides the two ends.

/** One end of a header: you, a seat, or the daemon. An unlisted seat keeps its name. */
export type Party = { kind: "human" } | { kind: "seat"; role: string; name: string; known: boolean } | { kind: "treehouse" };

export const HUMAN: Party = { kind: "human" };

/** The sessions the host lists, as far as resolving a name needs them. */
export interface Listed {
  id: string;
  role: string;
  identity: string;
  given?: string;
}

/** The part of a tool step that says where a send went. */
export interface SendStep {
  name: string;
  class: string;
  output?: string;
}

// `treehouse send` and send_message both answer `<state> <id> to <session>`, then
// an optional `: reason`. It is the one place the daemon names the target.
const RECEIPT = /^(?:queued|held|delivered|failed) \S+ to (\S+?)(?::|\s|$)/;

// `mcp__treehouse__send_message` in Claude Code, `treehouse.send_message` in Codex.
// Another server's send_message is not a seat.
const SEND_TOOL = /treehouse.*send_message$/;
const SEND_SHELL = /^Bash$|^shell$|^bash$/i;

/** Where a send step went, or undefined for any other step or one with no receipt yet. */
export function sendTarget(step: SendStep): string | undefined {
  const output = step.output?.trimStart();
  if (!output) return undefined;
  const receipt = RECEIPT.exec(output.split("\n", 1)[0] ?? "");
  if (!receipt) return undefined;
  if (SEND_TOOL.test(step.name)) return receipt[1];
  // A shell step counts only when its own output is the receipt.
  return step.class === "shell" && SEND_SHELL.test(step.name) ? receipt[1] : undefined;
}

/** True for a step that sends to another seat, whether or not its receipt has landed. */
export function isSend(step: { name: string; class: string; summary: string; fullSummary?: string }): boolean {
  if (SEND_TOOL.test(step.name)) return true;
  return step.class === "shell" && /\b(?:treehouse|aterm) send\b/.test(step.fullSummary ?? step.summary);
}

/** A seat named by session, identity, or role, the ways `send` takes a target. */
export function resolveSeat(target: string, listed: readonly Listed[]): Party {
  const found = listed.find((one) => one.id === target) ?? listed.find((one) => one.identity === target) ?? listed.find((one) => one.given === target);
  const byRole = found ? undefined : listed.filter((one) => one.role === target);
  const one = found ?? (byRole?.length === 1 ? byRole[0] : undefined);
  return one ? { kind: "seat", role: one.role, name: one.identity, known: true } : { kind: "seat", role: "", name: target, known: false };
}

/** The sender the daemon stamped. Its own lines read `aterm daemon` (COI-4505). */
export const seatParty = (from: { role: string; identity: string }): Party =>
  from.role === "aterm" && from.identity === "daemon" ? { kind: "treehouse" } : { kind: "seat", role: from.role, name: from.identity, known: true };
