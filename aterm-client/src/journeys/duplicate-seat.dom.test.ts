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

const newSeat = () => document.querySelector("h1")?.textContent?.includes("New-Seat") || null;
const own = async () => within(await bed.seatMenu()).getByRole("button", { name: "Duplicate this seat" }) as HTMLButtonElement;

it.each(["desktop", "phone"] as const)("starts another seat of the same role and harness from inside it, and lands on it, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  const duplicate = await own();
  const harness = [...document.querySelectorAll("aside.panel dt, nav.rail dt")].find((term) => term.textContent === "Harness")!.nextElementSibling!.textContent!.trim();
  expect(duplicate.disabled).toBe(false);
  duplicate.focus();
  expect(document.activeElement).toBe(duplicate);
  // A native Enter on a focused button is a click.
  fireEvent.click(document.activeElement!);
  await expect.poll(() => bed.mock.launches).toEqual([{ role: "frontend-eng", seat: harness }]);
  await bed.closeSidebar();
  await until(newSeat, "the new seat's heading");
  await until(() => document.querySelector(".xterm-rows"), "its terminal");
});

it("holds Duplicate while the host is reconnecting", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  const duplicate = await own();
  expect(duplicate.disabled).toBe(false);
  bed.mock.dials("refuse");
  bed.mock.dropClients();
  // A drop shows nothing in the quiet window (COI-4029), so fake time passes it.
  for (let left = 15_000; left > 0; left -= 1000) {
    await vi.advanceTimersByTimeAsync(1000);
    await pause(15);
  }
  await until(() => duplicate.disabled || null, "Duplicate held while the redial is refused");
  expect(duplicate.title).toBe("Reconnecting.");
  expect(bed.mock.launches).toHaveLength(0);
}, 30_000);
