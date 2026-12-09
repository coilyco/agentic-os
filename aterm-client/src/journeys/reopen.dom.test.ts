// COI-3323 item 10, COI-3518: a launch returns to the last host, on its overview.
import { afterEach, expect, it } from "vitest";
import { screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("reopening the page returns to the host's seat overview, with no tap and no seat open", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.beetle);
  await bed.reload();
  await screen.findByRole("heading", { name: "Seats", level: 1 });
  expect(document.querySelector(".xterm"), "no terminal is open").toBeNull();
  expect(screen.queryByRole("heading", { name: "Pick a host" }), "no host list in the way").toBeNull();
});

it("a first launch has nothing to return to, so it opens on Pick a host", async () => {
  bed = await startBed();
  await bed.reload();
  await until(() => screen.queryByRole("heading", { name: "Pick a host" }), "Pick a host");
});
