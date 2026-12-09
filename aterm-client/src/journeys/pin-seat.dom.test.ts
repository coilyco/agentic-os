// COI-3346: anyone can pin a seat. Pinned seats lead the list, the pin outlives a reload,
// and a role the roster marks pinned by default starts that way until a person unpins it.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const first = () => bed.listed()[0];
const pinOf = (identity: string) =>
  until(() => {
    const row = [...document.querySelectorAll<HTMLElement>(".seat-row")].find((each) => each.textContent?.includes(identity));
    return row && within(row).queryByRole("button", { name: "Pin to the top" });
  }, `the pin on ${identity}'s row`);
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
  await bed.openList();
  await expect.poll(first, { message: "roster order before any pin" }).toBe(SEATS.beetle.id);
  const pin = await pinOf("Griffin-Goose");
  expect(pin.getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(pin);
  await expect.poll(first).toBe(SEATS.griffin.id);
  expect((await pinOf("Griffin-Goose")).getAttribute("aria-pressed")).toBe("true");
  await reload();
  await expect.poll(first).toBe(SEATS.griffin.id);
});

it("pins and unpins the open seat from its sidebar", async () => {
  await start();
  const panel = await bed.sidebar();
  const own = () => within(panel).getByRole("button", { name: "Pin to the top" });
  fireEvent.click(own());
  await expect.poll(() => own().getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(own());
  await expect.poll(() => own().getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(await pinOf("Imp-Dragonfly"));
  await expect.poll(first).toBe(SEATS.imp.id);
});

it("starts a role pinned by default, and unpinning it sticks", async () => {
  await start({ pinnedRoles: ["prod-director"] });
  await expect.poll(first, { message: "the coordinator is pinned with no tap" }).toBe(SEATS.griffin.id);
  const pin = await pinOf("Griffin-Goose");
  expect(pin.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(pin);
  await expect.poll(first).toBe(SEATS.beetle.id);
  await reload();
  await expect.poll(first, { message: "unpinned stays unpinned after a reload" }).toBe(SEATS.beetle.id);
});
