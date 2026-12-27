import { describe, expect, it } from "vitest";
import { isSend, resolveSeat, sendTarget, seatParty } from "./direction";
import { peerMessage, rowsFor, type TranscriptItem } from "./transcript";

const listed = [
  { id: "frontend-eng-earnest-imp", role: "frontend-eng", identity: "Earnest Imp" },
  { id: "prod-director-eager-griffin", role: "prod-director", identity: "Eager Griffin" },
];

const tool = (name: string, cls: string, summary: string, output?: string): TranscriptItem => ({
  id: `t-${name}`,
  kind: "tool",
  tool: { name, class: cls as never, summary, ...(output !== undefined ? { output } : {}) },
});

describe("where a send step went", () => {
  it("reads the receipt of the send_message tool in Claude Code and Codex", () => {
    for (const name of ["mcp__treehouse__send_message", "treehouse.send_message"]) {
      expect(sendTarget({ name, class: "mcp", output: "delivered abc123 to prod-director-eager-griffin" })).toBe("prod-director-eager-griffin");
    }
  });

  it("reads the receipt of `treehouse send` run in a shell, with or without a reason", () => {
    expect(sendTarget({ name: "Bash", class: "shell", output: "queued 9f to frontend-eng-earnest-imp" })).toBe("frontend-eng-earnest-imp");
    expect(sendTarget({ name: "Bash", class: "shell", output: "held 9f to frontend-eng-earnest-imp: seat is at a permission card" })).toBe("frontend-eng-earnest-imp");
  });

  it("says nothing for a step with no receipt yet, or one that is not a send", () => {
    expect(sendTarget({ name: "mcp__treehouse__send_message", class: "mcp" })).toBeUndefined();
    expect(sendTarget({ name: "mcp__slack__send_message", class: "mcp", output: "delivered 1 to general" })).toBeUndefined();
    expect(sendTarget({ name: "Bash", class: "shell", output: "echo delivered 1 to x" })).toBeUndefined();
    expect(sendTarget({ name: "Read", class: "read", output: "delivered 1 to x" })).toBeUndefined();
  });

  it("knows a send is a send before its receipt lands", () => {
    expect(isSend({ name: "mcp__treehouse__send_message", class: "mcp", summary: "Called treehouse.send_message" })).toBe(true);
    expect(isSend({ name: "Bash", class: "shell", summary: "Ran treehouse send eng-platform hello" })).toBe(true);
    expect(isSend({ name: "Bash", class: "shell", summary: "Ran git status" })).toBe(false);
  });

  it("puts the recipient on the row, in every level", () => {
    const items = [tool("mcp__treehouse__send_message", "mcp", "Called treehouse.send_message", "delivered 7 to prod-director-eager-griffin"), tool("Bash", "shell", "Ran treehouse send x hi")];
    for (const level of ["focus", "default", "verbose"] as const) {
      const rows = rowsFor(items, level);
      expect(rows[0]).toMatchObject({ kind: "tool", send: { to: "prod-director-eager-griffin" } });
      expect(rows[1]).toMatchObject({ kind: "tool", send: {} });
      expect((rows[1] as { send: { to?: string } }).send.to).toBeUndefined();
    }
    expect(rowsFor([tool("Read", "read", "Read a.ts")], "default")[0]).not.toHaveProperty("send");
  });
});

describe("resolving a seat", () => {
  it("takes a session, an identity, or a role that names one seat", () => {
    expect(resolveSeat("prod-director-eager-griffin", listed)).toEqual({ kind: "seat", role: "prod-director", name: "Eager Griffin", known: true });
    expect(resolveSeat("Earnest Imp", listed)).toMatchObject({ role: "frontend-eng", known: true });
    expect(resolveSeat("prod-director", listed)).toMatchObject({ name: "Eager Griffin", known: true });
  });

  it("keeps the name of a seat the host no longer lists, and of a role held by two", () => {
    expect(resolveSeat("gone-seat", listed)).toEqual({ kind: "seat", role: "", name: "gone-seat", known: false });
    expect(resolveSeat("frontend-eng", [...listed, { id: "frontend-eng-b", role: "frontend-eng", identity: "B" }])).toMatchObject({ known: false });
  });
});

describe("a stamped line", () => {
  it("reads the daemon's own stamp as Treehouse, and leaves a seat so named alone", () => {
    const message = peerMessage({ id: "1", kind: "peer", text: "[from aterm daemon] beetle is idle" });
    expect(message.from && seatParty(message.from)).toEqual({ kind: "treehouse" });
    expect(seatParty({ role: "eng-platform", identity: "daemon" })).toMatchObject({ kind: "seat" });
  });

  it("names the sender from the stamp, so the recipient's header reads sender to itself", () => {
    const message = peerMessage({ id: "1", kind: "peer", text: "[from prod-director Eager Griffin] COI-4168" });
    expect(message.from && seatParty(message.from)).toEqual({ kind: "seat", role: "prod-director", name: "Eager Griffin", known: true });
    expect(message.text).toBe("COI-4168");
  });
});
