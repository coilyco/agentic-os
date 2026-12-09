// Start a seat. The mock plays the daemon's `launch`, then lists the new seat.
// COI-3480: the client opens that seat itself, unless a person has gone elsewhere first.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

async function toStartPanel(options: Parameters<typeof startBed>[0] = {}) {
  bed = await startBed(options);
  await bed.openSeat(SEATS.beetle);
  await bed.openList();
  // With a seat open the roles fold to one row (COI-4154).
  fireEvent.click(await screen.findByRole("button", { name: "Start a seat" }));
  fireEvent.click(await until(() => document.querySelector("#tab-role-frontend-eng"), "the role"));
  await screen.findByRole("group", { name: "Launch on a harness" });
}

const press = async (name: string) => fireEvent.click(await screen.findByRole("button", { name }));
const newSeatHeading = () => screen.queryByRole("heading", { name: "New-Seat", level: 1 });
const status = (text: RegExp) => until(() => screen.queryAllByRole("status").find((each) => text.test(each.textContent?.trim() ?? "")), `a status reading ${text}`);

it.each(["desktop", "phone"] as const)("starts a seat and opens it, on a %s", async (device) => {
  await toStartPanel({ device });
  await press("Launch on claude");
  await expect.poll(() => bed.mock.launches).toEqual([{ role: "frontend-eng", seat: "claude" }]);
  // The roster lists the new seat and the client opens it: no hunt through the list.
  await until(newSeatHeading, "the new seat open");
  expect(screen.queryByRole("group", { name: "Launch on a harness" }), "the Start panel has gone").toBeNull();
  await until(() => document.querySelector(".xterm"), "its terminal");
});

// COI-4101: no host picked. The bed's one daemon is the host placement picks.
it("starts a seat on any host, and says which host it landed on", async () => {
  await toStartPanel();
  await press("Start on claude, any host");
  await expect.poll(() => bed.mock.launches).toEqual([{ role: "frontend-eng", seat: "claude" }]);
  await until(newSeatHeading, "the new seat open");
  await status(/^Started frontend-eng on .+\.$/);
});

it("says it launched, then opens the new seat when a slow roster lists it", async () => {
  await toStartPanel({ launchDelayMs: 2500 });
  await press("Launch on claude");
  await status(/launched/);
  expect(newSeatHeading(), "not open before the roster lists it").toBeNull();
  await until(newSeatHeading, "the new seat open", 8000);
}, 15_000);

it("keeps a person's own pick when they open another seat while it waits", async () => {
  await toStartPanel({ launchDelayMs: 2500 });
  await press("Launch on claude");
  await expect.poll(() => bed.mock.launches).toHaveLength(1);
  await bed.switchSeat(SEATS.imp);
  const imp = () => screen.queryByRole("heading", { name: SEATS.imp.name, level: 1 });
  await until(imp, "the picked seat");
  await until(() => screen.queryByRole("tab", { name: /New-Seat/ }), "the new seat listed", 8000);
  expect(imp()).not.toBeNull();
  expect(newSeatHeading()).toBeNull();
}, 15_000);
