import { describe, expect, it } from "vitest";
import { decodeNotes, noteWho } from "./notes";
import { newestOf, orderStack, type StackItem } from "./notice-stack";
import type { Role } from "./roster";

const row = (id: string, at: string, extra: Record<string, unknown> = {}) => ({ id, session: "eng-platform-beetle-ox", role: "eng-platform", identity: "Beetle-Ox", text: `text ${id}`, at, ...extra });

describe("decodeNotes", () => {
  it("reads the daemon's rows and puts the newest first", () => {
    const notes = decodeNotes([row("aaaaaaaa", "2026-12-15T10:00:00Z"), row("bbbbbbbb", "2026-12-15T11:00:00Z")]);
    expect(notes.map((each) => each.id)).toEqual(["bbbbbbbb", "aaaaaaaa"]);
    expect(notes[0]).toEqual({ id: "bbbbbbbb", session: "eng-platform-beetle-ox", role: "eng-platform", identity: "Beetle-Ox", text: "text bbbbbbbb", at: Date.parse("2026-12-15T11:00:00Z") });
  });

  it("keeps line breaks and the whole text", () => {
    const text = `a\n\n${"b".repeat(1024)}`;
    expect(decodeNotes([row("aaaaaaaa", "2026-12-15T10:00:00Z", { text })])[0]!.text).toBe(text);
  });

  it("drops a row with no id or no text, and reads a time that does not parse as 0", () => {
    const notes = decodeNotes([row("", "2026-12-15T10:00:00Z"), row("aaaaaaaa", "2026-12-15T10:00:00Z", { text: "  \n" }), row("bbbbbbbb", "not a time"), null, 7]);
    expect(notes.map((each) => [each.id, each.at])).toEqual([["bbbbbbbb", 0]]);
  });

  it("reads anything that is not a list as no notes", () => {
    for (const raw of [undefined, null, "x", {}, 3]) expect(decodeNotes(raw)).toEqual([]);
  });

  it("keeps the daemon's order for notes left in the same second", () => {
    const same = "2026-12-15T10:00:00Z";
    expect(decodeNotes([row("firstone1", same), row("secondone", same)]).map((each) => each.id)).toEqual(["firstone1", "secondone"]);
  });
});

describe("noteWho", () => {
  const roles = [{ slug: "eng-platform", displayName: "Platform Engineer" }] as Role[];
  const note = decodeNotes([row("aaaaaaaa", "2026-12-15T10:00:00Z")])[0]!;

  it("names the seat and its role as the roster does", () => {
    expect(noteWho(note, roles)).toBe("Beetle-Ox, Platform Engineer");
  });

  it("falls back to the role's slug, then the session, then a plain word", () => {
    expect(noteWho(note, [])).toBe("Beetle-Ox, eng-platform");
    expect(noteWho({ ...note, identity: "" }, [])).toBe("eng-platform-beetle-ox, eng-platform");
    expect(noteWho({ ...note, identity: "", session: "", role: "" }, [])).toBe("A seat");
  });
});

describe("orderStack", () => {
  const item = (key: string, at: number): StackItem => ({ kind: "opened", key, at });

  it("is newest first across kinds", () => {
    const note = { kind: "note", key: "n", at: 30, note: decodeNotes([row("aaaaaaaa", "2026-12-15T10:00:00Z")])[0]! } satisfies StackItem;
    expect(orderStack([item("old", 10), note, { kind: "pages", key: "pages", at: 20 }]).map((each) => each.key)).toEqual(["n", "pages", "old"]);
  });

  it("keeps the order given for equal times, and leaves its input alone", () => {
    const given = [item("a", 5), item("b", 5), item("c", 5)];
    expect(orderStack(given).map((each) => each.key)).toEqual(["a", "b", "c"]);
    expect(given.map((each) => each.key)).toEqual(["a", "b", "c"]);
  });

  it("counts a group of pages as its newest page", () => {
    expect(newestOf(["2026-12-15T10:00:00Z", "2026-12-15T12:00:00Z", "junk"])).toBe(Date.parse("2026-12-15T12:00:00Z"));
    expect(newestOf([])).toBe(0);
  });
});
