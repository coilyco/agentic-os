import { describe, expect, it } from "vitest";
import { decodeListing, decodeMoved, decodePosted, decodeRead, LINEAR_REASONS, LinearRefused, refusalWords, safeUrl, stateWords } from "./linear";

const row = { key: "COI-1", title: "A record", url: "https://linear.example/COI-1", status: { name: "Todo", type: "unstarted" }, updated: "2026-12-27T15:00:00Z" };

describe("decodeListing", () => {
  it("keeps the rows in the order the host sent them, with the time as epoch milliseconds", () => {
    const got = decodeListing({ state: "ok", records: [row, { ...row, key: "COI-2", assignee: "Kai" }], more: true });
    expect(got.records.map((each) => each.key)).toEqual(["COI-1", "COI-2"]);
    expect(got.records[0]!.updated).toBe(Date.parse("2026-12-27T15:00:00Z"));
    expect(got.records[1]!.assignee).toBe("Kai");
    expect(got.more).toBe(true);
  });

  it("reads a state it does not know as unavailable, with nothing to draw", () => {
    expect(decodeListing({ state: "sulking", records: [row] })).toEqual({ state: "unavailable", records: [], more: false });
    expect(decodeListing(undefined)).toEqual({ state: "unavailable", records: [], more: false });
  });

  it("drops a row with no key and names a row's own key when it has no title", () => {
    const got = decodeListing({ state: "ok", records: [{ title: "no key" }, { key: "COI-3" }, "odd", null] });
    expect(got.records).toHaveLength(1);
    expect(got.records[0]).toMatchObject({ key: "COI-3", title: "COI-3", status: { name: "Unknown", type: "" } });
  });

  it("carries no rows from a state that is not ok, whatever else it sent", () => {
    expect(decodeListing({ state: "no_access", records: [row] }).records).toEqual([]);
  });
});

describe("decodeRead", () => {
  const whole = { ...row, description: "Words.", parent: { key: "COI-0", title: "Parent" }, children: [{ key: "COI-9", title: "Child", status: { name: "Done", type: "completed" } }], comments: [{ id: "a", author: "Kai", created: "2026-12-27T15:01:00Z", body: "First" }, { id: "b", body: "Second" }], next_statuses: [{ name: "Done", type: "completed" }, { name: "" }] };

  it("reads the record whole, comments in the order sent, and takes its next statuses from the host", () => {
    const got = decodeRead({ state: "ok", record: whole, more_comments: true });
    expect(got.record!.comments.map((each) => each.id)).toEqual(["a", "b"]);
    expect(got.record!.comments[1]!.author).toBeUndefined();
    expect(got.record!.nextStatuses).toEqual([{ name: "Done", type: "completed" }]);
    expect(got.record!.parent).toEqual({ key: "COI-0", title: "Parent" });
    expect(got.record!.children[0]!.status.name).toBe("Done");
    expect(got).toMatchObject({ more: false, moreComments: true });
  });

  it("reads an ok with no record as unavailable, since there is nothing to draw", () => {
    expect(decodeRead({ state: "ok" }).state).toBe("unavailable");
    expect(decodeRead({ state: "ok", record: { title: "no key" } }).state).toBe("unavailable");
  });

  it("passes the other states through", () => {
    expect(decodeRead({ state: "not_found" }).state).toBe("not_found");
    expect(decodeRead({ state: "no_access" }).record).toBeUndefined();
  });

  it("leaves a comment with no id out, since nothing could name it", () => {
    expect(decodeRead({ state: "ok", record: { ...whole, comments: [{ body: "no id" }] } }).record!.comments).toEqual([]);
  });
});

describe("the writes", () => {
  it("reads a posted comment", () => {
    expect(decodePosted({ state: "ok", comment: { id: "c1", created: "2026-12-27T15:02:00Z", body: "Hi" } })).toMatchObject({ state: "ok", comment: { id: "c1", body: "Hi" } });
  });

  it("does not call a write done when its answer carries nothing", () => {
    expect(decodePosted({ state: "ok" }).state).toBe("unavailable");
    expect(decodeMoved({ state: "ok", status: {} }).state).toBe("unavailable");
    expect(decodeMoved({ state: "unavailable" })).toEqual({ state: "unavailable" });
  });

  it("reads the status a record moved to", () => {
    expect(decodeMoved({ state: "ok", status: { name: "Done", type: "completed" } }).status).toEqual({ name: "Done", type: "completed" });
  });
});

describe("words", () => {
  it("has words for every refusal reason the reference names, and a fallback for any other", () => {
    for (const reason of ["passkey_required", "session_descendant", "not_configured", "read_only", "unknown_status"]) {
      expect(LINEAR_REASONS.has(reason)).toBe(true);
      expect(refusalWords(reason)).not.toBe(refusalWords("something_new"));
      expect(new LinearRefused(reason).message).toBe(refusalWords(reason));
    }
  });

  it("says a write that did not happen changed nothing", () => {
    expect(stateWords("unavailable", "write")).toMatch(/nothing changed/);
    expect(stateWords("not_found", "record")).toMatch(/no record/);
  });

  it("opens only web addresses", () => {
    expect(safeUrl("https://linear.example/x")).toBe("https://linear.example/x");
    expect(safeUrl("javascript:alert(1)")).toBe("");
    expect(safeUrl("not a url")).toBe("");
  });
});
