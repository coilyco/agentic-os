// COI-4039: no seat shows where it started, and a host with no transcript says so once.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = {
  name: SEATS.imp.id,
  role: "frontend-eng",
  identity: SEATS.imp.name,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
  origin: "window",
};

it("names no launch origin on a row or in a seat's header", async () => {
  bed = await startBed({ sessions: [imp] as never });
  await bed.openSeat(SEATS.imp);
  expect(document.querySelector("[data-origin]")).toBeNull();
  const tab = await screen.findByRole("tab", { name: /Imp-Dragonfly/ });
  expect(tab.getAttribute("aria-label")).not.toMatch(/started in a terminal window|started with no window/);
});

it("says once, above the five, that a host with no transcript shows only its screen", async () => {
  bed = await startBed({ sessions: [imp] as never });
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  fireEvent.click(await until(() => within(panel).queryByRole("button", { name: /^View: / }), "the View button"));
  const menu = await screen.findByRole("menu", { name: "View" });
  expect(within(menu).getAllByText(/This host sends no transcript/)).toHaveLength(1);
  expect(within(menu).getAllByRole("menuitemradio").filter((each) => (each as HTMLButtonElement).disabled).length).toBeGreaterThan(0);
});
