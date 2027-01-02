import { expect, it } from "vitest";
import { onlyPinned, parseAll } from "./overview-scope";

it("rests on pinned, and lists all only for a stored 1", () => {
  expect(parseAll(null)).toBe(false);
  expect(parseAll("0")).toBe(false);
  expect(parseAll("1")).toBe(true);
});

const seat = (id: string, state = "idle") => ({ id, state });
it("keeps pinned seats and failed launches, and drops a group left empty", () => {
  const groups = [
    { key: "pinned", seats: [seat("p1")] },
    { key: "needs", seats: [seat("n1")] },
    { key: "done", seats: [seat("d1"), seat("d2", "failed")] },
  ];
  const kept = onlyPinned(groups, (each) => each.id === "p1");
  expect(kept.map((group) => group.key)).toEqual(["pinned", "done"]);
  expect(kept[1]!.seats.map((each) => each.id)).toEqual(["d2"]);
});
