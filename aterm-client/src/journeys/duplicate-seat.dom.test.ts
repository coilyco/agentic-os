// COI-3742: a running seat starts another like it: same role, same harness, no
// conversation, and the app lands on the new seat as a launch does (COI-3480).
// The 44px target is layout, so not here.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { fireEvent, pause, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

const rowOf = (identity: string) => [...document.querySelectorAll<HTMLElement>(".seat-row")].find((each) => each.textContent?.includes(identity));
const newSeat = () => document.querySelector("h1")?.textContent?.includes("New-Seat") || null;

it.each(["desktop", "phone"] as const)("starts another seat of the same role and harness from the row, and lands on it, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.beetle);
  await bed.openList();
  const row = await until(() => rowOf(SEATS.imp.name), "Imp's row");
  const harness = row.querySelector(".harness")!.textContent!.trim();
  const duplicate = within(row).getByRole("button", { name: "Duplicate this seat" }) as HTMLButtonElement;
  expect(duplicate.disabled).toBe(false);
  fireEvent.click(duplicate);
  await expect.poll(() => bed.mock.launches).toEqual([{ role: "frontend-eng", seat: harness }]);
  await until(newSeat, "the new seat's heading");
  await until(() => document.querySelector(".xterm-rows"), "its terminal");
});

it("duplicates from the open seat's sidebar, by keyboard too", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const panel = await bed.sidebar();
  const own = within(panel).getByRole("button", { name: "Duplicate this seat" });
  own.focus();
  expect(document.activeElement).toBe(own);
  // A native Enter on a focused button is a click.
  fireEvent.click(document.activeElement!);
  await expect.poll(() => bed.mock.launches.map((each) => each.role)).toEqual(["frontend-eng"]);
  await bed.closeSidebar();
  await until(newSeat, "the new seat's heading");
});

it("holds Duplicate while the host is reconnecting", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.beetle);
  await bed.openList();
  const duplicate = () => within(rowOf(SEATS.imp.name)!).getByRole("button", { name: "Duplicate this seat" }) as HTMLButtonElement;
  expect(duplicate().disabled).toBe(false);
  bed.mock.dials("refuse");
  bed.mock.dropClients();
  // A drop shows nothing in the quiet window (COI-4029), so fake time passes it.
  for (let left = 15_000; left > 0; left -= 1000) {
    await vi.advanceTimersByTimeAsync(1000);
    await pause(15);
  }
  await until(() => duplicate().disabled || null, "Duplicate held while the redial is refused");
  expect(duplicate().title).toBe("Reconnecting.");
  expect(bed.mock.launches).toHaveLength(0);
}, 30_000);
