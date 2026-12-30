import { describe, expect, it } from "vitest";
import { addPush, donePush, MAX_PUSHES, parsePushes, pastDue, type Push, PUSH_DAYS, sections, tidy } from "./pushlog";

const DAY = 86_400_000;
const NOW = 1_800_000_000_000;
const push = (id: string, at: number, extra: Partial<Push> = {}): Push => ({ id, session: "s", role: "r", identity: "I", title: id, body: "", at, ...extra });

describe("pushlog", () => {
  it("keeps newest first, drops repeats and anything past the week", () => {
    const list = tidy([push("a", NOW - 1000), push("b", NOW - 10), push("a", NOW - 2000), push("old", NOW - PUSH_DAYS * DAY)], NOW);
    expect(list.map((each) => each.id)).toEqual(["b", "a"]);
  });

  it("caps the list", () => {
    const many = Array.from({ length: MAX_PUSHES + 20 }, (_, i) => push(`n${i}`, NOW - i));
    expect(tidy(many, NOW)).toHaveLength(MAX_PUSHES);
  });

  it("adds a ping once and keeps what it already says", () => {
    const first = donePush(addPush([], push("a", NOW, { needs: true }), NOW), "a");
    expect(addPush(first, push("a", NOW, { needs: true }), NOW)[0]!.done).toBe(true);
  });

  it("reads stored text and ignores damage", () => {
    expect(parsePushes("nope", NOW)).toEqual([]);
    expect(parsePushes(JSON.stringify([{ id: 1 }, push("a", NOW)]), NOW).map((each) => each.id)).toEqual(["a"]);
    expect(parsePushes(null, NOW)).toEqual([]);
  });

  it("puts open asks first by deadline, and everything else under FYI", () => {
    const list = [
      push("fyi", NOW - 5),
      push("late", NOW - 4, { needs: true, deadline: NOW + 2000 }),
      push("soon", NOW - 3, { needs: true, deadline: NOW + 1000 }),
      push("done", NOW - 2, { needs: true, done: true }),
      push("answered", NOW - 1, { needs: true }),
    ];
    const split = sections(list, (note) => note.id === "answered");
    expect(split.needs.map((each) => each.id)).toEqual(["soon", "late"]);
    expect(split.fyi.map((each) => each.id)).toEqual(["answered", "done", "fyi"]);
  });

  it("says when a deadline has gone by", () => {
    expect(pastDue(push("a", NOW, { deadline: NOW - 1 }), NOW)).toBe(true);
    expect(pastDue(push("a", NOW, { deadline: NOW + 1 }), NOW)).toBe(false);
    expect(pastDue(push("a", NOW), NOW)).toBe(false);
  });
});
