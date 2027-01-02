// anyone can pin a seat. Pinned seats lead the list, the pin outlives a reload,
// and a role the roster marks pinned by default starts that way until a person unpins it.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed, type Seat } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const first = () => bed.listed()[0];
// A row is only the way into a seat, so a pin is set from inside it.
const pinIn = async (seat: Seat) => {
  await bed.switchSeat(seat);
  const panel = await bed.seatMenu();
  return until(() => within(panel).queryByRole("button", { name: "Pin to the top" }), `the pin in ${seat.name}'s sidebar`);
};
const rowOf = (identity: string) => [...document.querySelectorAll<HTMLElement>('[id^="tab-session-"]')].find((each) => each.textContent?.includes(identity));
// A reload rests on the seat overview, so the list is already on screen.
const reload = async () => {
  await bed.reload();
  await screen.findByRole("heading", { name: "Seats", level: 1 });
};

async function start(options: Parameters<typeof startBed>[0] = {}) {
  bed = await startBed(options);
  await bed.openSeat(SEATS.imp);
}

it.each(["desktop", "phone"] as const)("leads the list with a pinned seat, after a reload too, on a %s", async (device) => {
  await start({ device });
  const pin = await pinIn(SEATS.griffin);
  expect(pin.getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(pin);
  await expect.poll(() => pin.getAttribute("aria-pressed")).toBe("true");
  await bed.openList();
  await expect.poll(first, { message: "a pinned seat leads, ahead of the roster order" }).toBe(SEATS.griffin.id);
  await reload();
  await expect.poll(first).toBe(SEATS.griffin.id);
});

it("pins and unpins the open seat from its sidebar, and its row says pinned", async () => {
  await start();
  const panel = await bed.seatMenu();
  const own = () => within(panel).getByRole("button", { name: "Pin to the top" });
  fireEvent.click(own());
  await expect.poll(() => own().getAttribute("aria-pressed")).toBe("true");
  await expect.poll(first).toBe(SEATS.imp.id);
  await until(() => /pinned/.test(rowOf("Imp-Dragonfly")!.getAttribute("aria-label") ?? ""), "the row saying pinned");
  fireEvent.click(own());
  await expect.poll(() => own().getAttribute("aria-pressed")).toBe("false");
});

it.each(["desktop", "phone"] as const)("keeps pin and Close buttons off a sidebar row, in its menu instead, on a %s", async (device) => {
  await start({ device });
  await bed.openList();
  const row = await until(() => rowOf("Griffin-Goose"), "Griffin-Goose's row");
  expect(within(row.closest<HTMLElement>('[role="tablist"]')!).queryAllByRole("button")).toEqual([]);
});

it("starts a role pinned by default, and unpinning it sticks", async () => {
  await start({ pinnedRoles: ["prod-director"] });
  await expect.poll(first, { message: "the coordinator is pinned with no tap" }).toBe(SEATS.griffin.id);
  const pin = await pinIn(SEATS.griffin);
  expect(pin.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(pin);
  await expect.poll(() => pin.getAttribute("aria-pressed")).toBe("false");
  // The seat on screen stays listed, so the row is what says it is unpinned.
  await until(() => !/pinned/.test(rowOf("Griffin-Goose")!.getAttribute("aria-label") ?? ""), "the row no longer saying pinned");
  await reload();
  await expect.poll(first, { message: "unpinned stays unpinned after a reload" }).toBe(SEATS.beetle.id);
});
