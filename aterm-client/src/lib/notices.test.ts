import { expect, it } from "vitest";
import { addNotice, dropNotice, dropSeatNotices, MAX_NOTICES, MAX_SEEN, NOTICE_DAYS, parseNotices, reconcile, tidy, tidySeen } from "./notices";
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

it("keeps the machine's own notes that it still holds, and drops the ones another device put away", () => {
  const list = [
    { ...note("held"), host: "h1", kept: true as const },
    { ...note("gone"), host: "h1", kept: true as const },
    { ...note("elsewhere"), host: "h2", kept: true as const },
    { ...note("old-daemon"), host: "h1" },
  ];
  expect(reconcile(list, "h1", ["held"]).map((each) => each.id)).toEqual(["held", "elsewhere", "old-daemon"]);
});

it("keeps what was put away a week at most, once each, and a hundred", () => {
  const day = 86_400_000;
  const list = [{ id: "a", at: NOW - 1 }, { id: "a", at: NOW - 5 }, { id: "old", at: NOW - NOTICE_DAYS * day }];
  expect(tidySeen(list, NOW).map((each) => each.id)).toEqual(["a"]);
  const many = Array.from({ length: MAX_SEEN + 20 }, (_, i) => ({ id: `n${i}`, at: NOW - i }));
  expect(tidySeen(many, NOW)).toHaveLength(MAX_SEEN);
});
