// COI-4804: which decision stands when a daemon's set meets this device's own.
import { beforeEach, expect, it } from "vitest";
import { decisions, dismissRows, pageMemory, putAway, restoreRow, takeDismissals } from "./page-dismissals.svelte";

const row = { id: "p", waiting: false, changed: null, seatEnded: false };
beforeEach(() => void delete pageMemory.dismissed.p);

it("lets the later decision win, a restore included", () => {
  dismissRows([row], 100);
  takeDismissals([{ pageId: "p", at: 50, dismissed: false }]);
  expect(putAway("p", 0)).toBe(true);
  takeDismissals([{ pageId: "p", at: 200, dismissed: false }]);
  expect(putAway("p", 0)).toBe(false);
});

it("takes the daemon's time for this device's own write, even an earlier one", () => {
  dismissRows([row], 5000);
  takeDismissals([{ pageId: "p", at: 100, dismissed: true }], "p");
  expect(decisions()).toContainEqual({ pageId: "p", at: 100, dismissed: true });
});

it("keeps a restore to hand over, so an older dismissal cannot return", () => {
  dismissRows([row], 100);
  restoreRow(row, 200);
  expect(decisions()).toContainEqual({ pageId: "p", at: 200, dismissed: false });
});

it("never dates a dismissal before the version it put away", () => {
  dismissRows([{ ...row, changed: 900 }], 100);
  expect(putAway("p", 900)).toBe(true);
  expect(putAway("p", 901)).toBe(false);
});
