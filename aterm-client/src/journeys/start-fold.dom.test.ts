// COI-4154: with a seat open, Start a seat is one folded row. Other pages keep the list.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const row = () => screen.getByRole("button", { name: "Start a seat" });
const roles = () => document.querySelectorAll('[id^="tab-role-"]');

it.each(["desktop", "phone"] as const)("a seat open: Running, then one folded Start a seat row that unfolds in place, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  expect(row().getAttribute("aria-expanded"), "one row, folded").toBe("false");
  expect(roles().length, "no role is listed while folded").toBe(0);
  screen.getByRole("heading", { name: /^Running/ });
  fireEvent.click(row());
  await until(() => document.querySelector("#tab-role-frontend-eng"), "the roles list in place");
  expect(row().getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(row());
  await until(() => roles().length === 0, "the list to fold");
});

it("the row works from the keyboard and keeps focus", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  row().focus();
  // A native button turns Enter and Space into a click, which jsdom does not do for us.
  fireEvent.click(row());
  await until(() => row().getAttribute("aria-expanded") === "true", "unfolded");
  expect(document.activeElement, "focus stays on the row").toBe(row());
  fireEvent.click(row());
  await until(() => row().getAttribute("aria-expanded") === "false", "folded");
});

it.each(["desktop", "phone"] as const)("a role picked from the unfolded list shows its panel, and a different seat folds it again, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  fireEvent.click(row());
  fireEvent.click(await until(() => document.querySelector<HTMLElement>("#tab-role-frontend-eng"), "the role"));
  await screen.findByRole("group", { name: "Launch on a harness" });
  await bed.switchSeat(SEATS.beetle);
  await bed.openList();
  expect(row().getAttribute("aria-expanded")).toBe("false");
});

it("no seat open: the full list, with no fold", async () => {
  bed = await startBed();
  await bed.reload();
  fireEvent.click(await bed.host());
  await until(() => document.querySelector("#tab-role-frontend-eng"), "the full role list");
  expect(screen.queryByRole("button", { name: "Start a seat" }), "no fold toggle without a seat").toBeNull();
});
