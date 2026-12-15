// COI-3238 item 3: a seat's row should say what it is doing, not only idle or working.
// COI-3323 item 6: a phone's seat sheet folds Start a seat into one row under the seats.
// Which row carries the green line, row heights, and where the sheet ends are layout.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const TIME = /\b\d+\s?(s|m|h|sec|min|hr)\b/;

it("says on a row how long the seat has been in its state", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  await until(() => bed.entry(SEATS.imp)?.textContent && TIME.test(bed.entry(SEATS.imp)!.textContent!), "a time in the row");
});

it.each(["desktop", "phone"] as const)("writes no role or harness on a seat's card, and says both in its name and its sidebar, on a %s (COI-5075)", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  const row = await until(() => bed.entry(SEATS.imp), "Imp's row");
  expect(row.textContent).not.toContain("Frontend Engineer");
  expect(row.textContent).not.toContain("claude");
  expect(row.getAttribute("aria-label")).toContain("Frontend Engineer on claude");
  const panel = await bed.seatMenu();
  const reading = (term: string) => [...document.querySelectorAll("dt")].find((each) => each.textContent === term)?.nextElementSibling?.textContent;
  await until(() => panel && reading("Role") === "Frontend Engineer", "the role in the seat's sidebar");
  expect(reading("Harness")).toBe("claude");
});

it("folds Start a seat into one row under the seats, and unfolds it to the roles, on a phone", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  const row = await until(() => screen.queryByRole("button", { name: "Start a seat" }), "Start a seat");
  expect(row.getAttribute("aria-expanded")).toBe("false");
  expect(document.querySelectorAll(".chips"), "a role is listed while it is folded").toHaveLength(0);
  fireEvent.click(row);
  await until(() => row.getAttribute("aria-expanded") === "true", "the row to unfold");
  await until(() => document.querySelector(".chips [role=tab]"), "the first role");
});
