// vines grow on the vertical edges on a desktop, and a phone has one
// under its seat bar instead. They are hidden from assistive tech. Their leaves are drawn
// from a measured width, so where they sit, their reach and the grow-in are not checked.
import { afterEach, expect, it } from "vitest";
import { screen, SEATS, startBed, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

// The edge decoration only. A loading vine has its own journey.
const vines = () => [...document.querySelectorAll(".vine:not(.loading)")];

it("on a desktop a vine grows on each edge of the transcript, hidden from assistive tech", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  await bed.sidebar();
  expect(vines(), "one on the sidebar's edge, one on the side panel's").toHaveLength(2);
  for (const vine of vines()) {
    expect(vine.getAttribute("aria-hidden")).toBe("true");
  }
  expect(screen.queryByRole("img", { name: /vine|leaf/i }), "no vine in what a screen reader hears").toBeNull();
  expect(document.body.textContent).not.toMatch(/vine|leaf/i);
});

it("on a desktop the right rail has the left sidebar's vine while its panel is shut (COI-5263)", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  expect(document.querySelector("nav.rail .vine"), "the rail's own edge").not.toBeNull();
  expect(vines(), "one beside the sidebar, one on the rail").toHaveLength(2);
  await bed.sidebar();
  expect(document.querySelector("nav.rail .vine"), "the open panel's handle carries it instead").toBeNull();
});

it("on a phone the seat bar's lower edge is a vine", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  expect(document.querySelector(".bar-edge .vine"), "the vine under the seat bar (COI-4130)").not.toBeNull();
});
