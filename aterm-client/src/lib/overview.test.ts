import { describe, expect, it } from "vitest";
import { groupOf, groupSeats } from "./overview";
import type { Session } from "./protocol";

const seat = (id: string, patch: Partial<Session> = {}): Session => ({ id, role: "r", seat: "claude", identity: id, state: "idle", pending: 0, drafting: false, paste: true, degraded: [], ...patch });
const none = { needs: new Set<string>(), unseen: {} };
const keys = (groups: ReturnType<typeof groupSeats>) => groups.map((group) => group.key);
const ids = (groups: ReturnType<typeof groupSeats>, key: string) => groups.find((group) => group.key === key)?.seats.map((each) => each.id);

describe("groupOf", () => {
  it("puts a seat with an open ask in needs you, whatever its state says", () => {
    const context = { ...none, needs: new Set(["a"]) };
    expect(groupOf(seat("a", { state: "working" }), context)).toBe("needs");
    expect(groupOf(seat("a", { state: "idle" }), context)).toBe("needs");
  });

  it("puts a working seat in working and an idle one in done", () => {
    expect(groupOf(seat("a", { state: "working" }), none)).toBe("working");
    expect(groupOf(seat("a", { state: "idle" }), none)).toBe("done");
  });

  it("keeps a failed launch out of working, so it reads as done", () => {
    expect(groupOf(seat("a", { state: "failed" }), none)).toBe("done");
  });

  // COI-5394: a start past the daemon's grace waits at a screen only a person can answer.
  it("puts a start held past its grace in needs you, and a fresh start in working", () => {
    const now = 1_000_000_000;
    const start = (since: number, patch: Partial<Session> = {}) => seat("s", { state: "working", starting: true, stateSince: now - since * 1000, ...patch });
    expect(groupOf(start(20), { ...none, now })).toBe("working");
    expect(groupOf(start(179), { ...none, now })).toBe("working");
    expect(groupOf(start(180), { ...none, now })).toBe("needs");
    expect(groupOf(start(21 * 3600), { ...none, now })).toBe("needs");
  });

  it("leaves a stalled start that failed in done, and a working seat that is not starting in working", () => {
    const now = 1_000_000_000;
    expect(groupOf(seat("a", { state: "failed", starting: true, stateSince: now - 9_999_000 }), { ...none, now })).toBe("done");
    expect(groupOf(seat("a", { state: "working", stateSince: now - 9_999_000 }), { ...none, now })).toBe("working");
  });
});

describe("groupSeats", () => {
  it("orders the groups needs you, working, done", () => {
    const groups = groupSeats([seat("d"), seat("w", { state: "working" }), seat("n")], { ...none, needs: new Set(["n"]) });
    expect(keys(groups)).toEqual(["needs", "working", "done"]);
    expect(groups.map((group) => group.title)).toEqual(["Needs you", "Working", "Done"]);
  });

  it("leaves an empty group out, so no heading sits over nothing", () => {
    expect(keys(groupSeats([seat("w", { state: "working" })], none))).toEqual(["working"]);
    expect(groupSeats([], none)).toEqual([]);
  });

  it("lists a stalled start under needs you, ahead of working, and a pinned one stays pinned", () => {
    const now = 1_000_000_000;
    const parked = seat("parked", { state: "working", starting: true, stateSince: now - 3600_000 });
    const groups = groupSeats([seat("w", { state: "working" }), parked, seat("pin", { state: "working", starting: true, stateSince: now - 3600_000 })], { ...none, now, pinned: (each) => each.id === "pin" });
    expect(keys(groups)).toEqual(["pinned", "needs", "working"]);
    expect(ids(groups, "needs")).toEqual(["parked"]);
    expect(ids(groups, "pinned")).toEqual(["pin"]);
  });

  it("puts the seat that has waited longest first in needs you, and a seat with no reading last", () => {
    const groups = groupSeats([seat("new", { stateSince: 9000 }), seat("blank"), seat("old", { stateSince: 1000 })], { ...none, needs: new Set(["new", "blank", "old"]) });
    expect(ids(groups, "needs")).toEqual(["old", "new", "blank"]);
  });

  it("puts a reply Kai has not read before one she has, inside done", () => {
    const groups = groupSeats([seat("read", { stateSince: 1000 }), seat("unread", { stateSince: 9000 })], { ...none, unseen: { unread: true } });
    expect(ids(groups, "done")).toEqual(["unread", "read"]);
  });

  it("keeps roster order inside working, and for seats with no reading", () => {
    const groups = groupSeats([seat("b", { state: "working" }), seat("a", { state: "working" }), seat("y"), seat("x")], none);
    expect(ids(groups, "working")).toEqual(["b", "a"]);
    expect(ids(groups, "done")).toEqual(["y", "x"]);
  });

  it("does not reorder or mutate the list it was given", () => {
    const given = [seat("b", { stateSince: 9 }), seat("a", { stateSince: 1 })];
    groupSeats(given, { ...none, needs: new Set(["a", "b"]) });
    expect(given.map((each) => each.id)).toEqual(["b", "a"]);
  });
});

describe("pinned seats (COI-3908)", () => {
  const pinned = (...names: string[]) => ({ ...none, pinned: (session: { id: string }) => names.includes(session.id) });

  it("lead in their own group above needs you, whatever their state, and show once", () => {
    const groups = groupSeats([seat("w", { state: "working" }), seat("n"), seat("pinbusy", { state: "working" }), seat("pinask"), seat("d")], { ...pinned("pinbusy", "pinask"), needs: new Set(["n", "pinask"]) });
    expect(keys(groups)).toEqual(["pinned", "needs", "working", "done"]);
    expect(ids(groups, "pinned")).toEqual(["pinbusy", "pinask"]);
    expect(ids(groups, "needs")).toEqual(["n"]);
    expect(ids(groups, "working")).toEqual(["w"]);
    expect(groups.flatMap((group) => group.seats.map((each) => each.id)).sort()).toEqual(["d", "n", "pinask", "pinbusy", "w"]);
  });

  it("keep the state a row says, so a pinned seat that asks still reads as needing Kai", () => {
    const context = { ...pinned("pinask"), needs: new Set(["pinask"]) };
    expect(groupOf(seat("pinask"), context)).toBe("needs");
  });

  it("leave no Pinned heading when nothing is pinned", () => {
    expect(keys(groupSeats([seat("a")], pinned()))).toEqual(["done"]);
  });
});
