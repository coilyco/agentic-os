import { expect, it } from "vitest";
import { addNotice, dropNotice, dropSeatNotices, MAX_NOTICES, NOTICE_DAYS, parseNotices, tidy } from "./notices";
import type { Notify } from "./protocol";

const NOW = Date.parse("2026-12-29T20:30:00Z");
const note = (id: string, extra: Partial<Notify> = {}): Notify => ({ id, session: "prod-director-calm", role: "prod-director", identity: "Calm-Griffin", title: "Title", body: "Body", at: NOW - 1000, ...extra });

it("keeps the newest first and the same id once", () => {
  const list = addNotice(addNotice([], note("a", { at: NOW - 5000 }), NOW), note("b"), NOW);
  expect(list.map((each) => each.id)).toEqual(["b", "a"]);
  expect(addNotice(list, note("a", { at: NOW - 5000 }), NOW)).toHaveLength(2);
});

it("lets a ping go after a week and keeps only the newest fifty", () => {
  const old = note("old", { at: NOW - NOTICE_DAYS * 86_400_000 });
  expect(tidy([old, note("new")], NOW).map((each) => each.id)).toEqual(["new"]);
  const many = Array.from({ length: MAX_NOTICES + 5 }, (_, at) => note(`n${at}`, { at: NOW - at }));
  expect(tidy(many, NOW)).toHaveLength(MAX_NOTICES);
  expect(tidy(many, NOW)[0]!.id).toBe("n0");
});

it("reads storage that is empty, broken or half right without throwing", () => {
  expect(parseNotices(null, NOW)).toEqual([]);
  expect(parseNotices("{not json", NOW)).toEqual([]);
  expect(parseNotices(JSON.stringify({ id: "a" }), NOW)).toEqual([]);
  expect(parseNotices(JSON.stringify([note("a"), { id: 3 }, null]), NOW).map((each) => each.id)).toEqual(["a"]);
});

it("drops one ping, or a seat's pings once it is opened, and leaves a page ping for its page", () => {
  const list = [note("a"), note("b", { session: "other" }), note("c", { page: "pg_aaaaaaaaaaaaaaaaaaaa" })];
  expect(dropNotice(list, "b").map((each) => each.id)).toEqual(["a", "c"]);
  expect(dropSeatNotices(list, "prod-director-calm").map((each) => each.id)).toEqual(["b", "c"]);
});
