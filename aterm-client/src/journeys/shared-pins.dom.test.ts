// COI-3917: the daemon holds the pins, so a pin set on one client shows on another,
// an unpin clears both, and a device's own pins move to the daemon once.
import { createRequire } from "node:module";
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed, type Seat } from "./bed.ts";

const { WebSocket: Peer } = createRequire(`${import.meta.dirname}/bed`)("ws") as { WebSocket: typeof WebSocket };

let bed: Bed;
const peers: WebSocket[] = [];
afterEach(async () => {
  for (const peer of peers.splice(0)) peer.close();
  await bed.stop();
});

/** Another device on the same daemon: it speaks the protocol with no page. */
async function another(): Promise<{ pin(seat: Seat, pinned: boolean): void }> {
  const socket = new Peer(`ws://${new URL(bed.mock.url).host}/`);
  peers.push(socket);
  await new Promise((resolve) => socket.addEventListener("open", resolve, { once: true }));
  socket.send(JSON.stringify({ type: "hello" }));
  let id = 0;
  return { pin: (seat, pinned) => socket.send(JSON.stringify({ type: "pin", id: `peer-${(id += 1)}`, session: seat.id, pinned })) };
}

const pinnedRows = () => [...document.querySelectorAll<HTMLElement>('section[data-group="pinned"] li')];
const pinnedNames = () => pinnedRows().map((row) => row.textContent ?? "");
/** A pin is set from inside a seat: its sidebar holds the toggle (COI-4050). */
async function pinOf(seat: Seat): Promise<HTMLElement> {
  await bed.switchSeat(seat);
  const panel = await bed.seatMenu();
  return until(() => within(panel).queryByRole("button", { name: "Pin to the top" }), `the pin in ${seat.name}'s sidebar`);
}
const overview = async () => {
  await bed.reload();
  fireEvent.click(await bed.host());
  await screen.findByRole("region", { name: "Seats" });
};

it("shows a pin set on another client in Pinned, and an unpin clears it", async () => {
  bed = await startBed({ pins: true });
  await overview();
  const there = await another();
  there.pin(SEATS.griffin, true);
  await expect.poll(() => bed.mock.pinsNow().pinned).toEqual([SEATS.griffin.id]);
  await until(() => pinnedRows().length === 1 || null, "the other client's pin in Pinned");
  expect(pinnedNames()[0]).toContain(SEATS.griffin.name);
  there.pin(SEATS.griffin, false);
  await until(() => pinnedRows().length === 0 || null, "the unpin to clear it");
});

it("moves a pin set here to the daemon, and the other client's unpin undoes it", async () => {
  bed = await startBed({ pins: true });
  await bed.openSeat(SEATS.imp);
  const pin = await pinOf(SEATS.griffin);
  fireEvent.click(pin);
  await expect.poll(() => bed.mock.pinsNow().pinned).toEqual([SEATS.griffin.id]);
  await expect.poll(() => bed.listed()[0], { message: "the pinning client's own list" }).toBe(SEATS.griffin.id);
  const there = await another();
  there.pin(SEATS.griffin, false);
  await expect.poll(() => pin.getAttribute("aria-pressed")).toBe("false");
});

it("moves a device's own pins to the daemon once, and the daemon's choice wins", async () => {
  bed = await startBed({ pins: true });
  const there = await another();
  // The daemon already holds an unpin for Griffin-Goose, set on another device.
  there.pin(SEATS.griffin, true);
  there.pin(SEATS.griffin, false);
  await expect.poll(() => bed.mock.pinsNow().unpinned).toEqual([SEATS.griffin.id]);
  localStorage.setItem("aterm.pins.v1", JSON.stringify({ pinned: [SEATS.beetle.id, SEATS.griffin.id], unpinned: [] }));
  await overview();
  await expect.poll(() => bed.mock.pinsNow()).toEqual({ pinned: [SEATS.beetle.id], unpinned: [SEATS.griffin.id] });
  await until(() => pinnedRows().length === 1 || null, "one pinned row");
  expect(pinnedNames()[0]).toContain(SEATS.beetle.name);
  await expect.poll(() => JSON.parse(localStorage.getItem("aterm.pins-merged.v1") ?? "[]").length, { message: "the merge is remembered" }).toBe(1);
  // Unpinned elsewhere, it stays so after a reload: the local copy is not read again.
  there.pin(SEATS.beetle, false);
  await until(() => pinnedRows().length === 0 || null, "the unpin to clear it");
  await overview();
  await expect.poll(() => bed.mock.pinsNow().pinned).toEqual([]);
  expect(pinnedRows()).toHaveLength(0);
});

it("says a locked device cannot pin, and the pin goes back", async () => {
  bed = await startBed({ pins: true });
  await bed.openSeat(SEATS.imp);
  const pin = await pinOf(SEATS.griffin);
  bed.mock.lockAll();
  fireEvent.click(pin);
  // Once in the read-only banner, and once more as the pin's own refusal.
  await until(() => screen.queryAllByText(/This device is locked/).length === 2 || null, "the refusal said");
  expect(pin.getAttribute("aria-pressed")).toBe("false");
  expect(bed.mock.pinsNow()).toEqual({ pinned: [], unpinned: [] });
});
