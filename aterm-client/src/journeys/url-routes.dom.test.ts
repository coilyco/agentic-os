// What is on screen shows in the address, so it links, reloads and steps (COI-6366).
// Seats, Settings and the other full panels each write a hash route.
import { afterEach, beforeEach, expect, it } from "vitest";
import { pause, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
// Each test starts at the bare address, whatever the last left in the history.
beforeEach(() => {
  jsdom.reconfigure({ url: `${location.origin}/` });
  history.replaceState(null, "", "/");
});
afterEach(() => bed.stop());

const hash = () => location.hash;
// The app the page loaded, not the copy imported before the bed reset its modules.
const live = () => import("../lib/app.svelte");
const back = async () => {
  history.back();
  await pause(60);
};

it.each(["desktop", "phone"] as const)("on a %s: a seat and Settings each write their route, and Back unwinds both", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  const { app, openSettings } = await live();
  await until(() => hash() === `#/seat/${SEATS.imp.id}`, "the seat's route");

  await back();
  await until(() => app.selectedSession === null && hash() === "", "the overview with no route");

  openSettings();
  await until(() => hash() === "#/settings", "the Settings route");
  await back();
  await until(() => !app.settingsOpen && hash() === "", "Settings closed and the route gone");
  expect(screen.queryByRole("region", { name: "Settings" })).toBeNull();

  // Forward lands on Settings again, because Settings was a step in the history.
  history.forward();
  await until(() => app.settingsOpen && hash() === "#/settings", "Settings again");
});

it("an address with a route opens that screen on load, and the route stays in the address", async () => {
  bed = await startBed();
  jsdom.reconfigure({ url: `${location.origin}/#/settings` });
  await bed.load();
  const { app } = await live();
  await until(() => app.settingsOpen, "Settings opened from the address");
  await until(() => hash() === "#/settings", "the route written back by Settings' own entry");
  await back();
  await until(() => !app.settingsOpen, "Back leaves Settings");
});

it("an address naming a seat opens it once it is listed", async () => {
  bed = await startBed();
  jsdom.reconfigure({ url: `${location.origin}/#/seat/${SEATS.imp.id}` });
  await bed.load();
  const { app } = await live();
  // A reload attaches the machine last used. The bed picks it, as that would.
  await bed.pickHost();
  await until(() => app.selectedSession === SEATS.imp.id, "the seat from the address");
  await until(() => hash() === `#/seat/${SEATS.imp.id}`, "the seat's route");
});

it("an address that is not a route is left alone", async () => {
  bed = await startBed();
  jsdom.reconfigure({ url: `${location.origin}/#section` });
  await bed.load();
  const { app } = await live();
  await pause(200);
  expect(hash()).toBe("#section");
  expect(app.settingsOpen).toBe(false);
});
