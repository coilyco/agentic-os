// Journey: the Notify when closed switch (COI-2559), worst states first. Delivery to a
// phone is COI-2568 and is not here.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
// Unstubbing globals here would take the bed's own with them, so the file's last test is
// the one that leaves a blocked browser behind, and the first needs a plain one.
afterEach(() => bed.stop());

const notify = () => screen.queryAllByRole("switch", { name: "Notify when closed" })[0] as HTMLInputElement | undefined;

// Alerts live in Settings (COI-3521), one tap from the host page.
async function openAlerts(): Promise<void> {
  await bed.reload();
  fireEvent.click(await bed.host());
  const home = await screen.findByRole("region", { name: "Seats" });
  fireEvent.click(within(home).getByRole("button", { name: "Settings" }));
  await until(() => screen.queryAllByRole("switch", { name: "Sound" })[0], "the Alerts group");
}

/** A browser that can push and has been told no, as with notifications blocked. */
function blocked(): void {
  vi.stubGlobal("Notification", Object.assign(function () {}, { permission: "denied", requestPermission: async () => "denied" }));
  const worker = { ready: new Promise(() => {}), getRegistration: async () => undefined, addEventListener() {}, removeEventListener() {}, startMessages() {} };
  Object.defineProperty(navigator, "serviceWorker", { value: worker, configurable: true });
  vi.stubGlobal("PushManager", function () {});
}

it("a host with no push key offers no switch, and nothing about notifications", async () => {
  bed = await startBed();
  await openAlerts();
  expect(notify()).toBeUndefined();
});

it("a host with a push key offers the switch off, before anything is asked", async () => {
  bed = await startBed({ webPush: true });
  blocked();
  await openAlerts();
  const found = await until(notify, "the switch");
  expect(found.checked).toBe(false);
  expect(bed.mock.pushCalls).toEqual([]);
});

it("a browser that blocks notifications says so, and the switch stays off", async () => {
  bed = await startBed({ webPush: true });
  blocked();
  await openAlerts();
  fireEvent.click(await until(notify, "the switch"));
  await until(() => screen.queryAllByRole("alert").find((each) => /blocked for this site/.test(each.textContent ?? "")), "the blocked notice");
  expect(notify()!.checked).toBe(false);
  // Permission goes first, so the daemon heard nothing.
  expect(bed.mock.pushCalls).toEqual([]);
});

it("a locked device on a host with a push key is told why before the browser is asked for anything", async () => {
  bed = await startBed({ webPush: true, lock: true });
  blocked();
  await openAlerts();
  fireEvent.click(await until(notify, "the switch"));
  await until(() => screen.queryAllByRole("alert").find((each) => /coilyco\.dev/.test(each.textContent ?? "")), "the locked notice");
  expect(notify()!.checked).toBe(false);
  expect(bed.mock.pushCalls).toEqual([]);
});
