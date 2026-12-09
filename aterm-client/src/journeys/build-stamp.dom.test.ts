// COI-4028: every screen names its build in the top left until v1. COI-4087: as
// "client // daemon // time". The mock daemon says `testbed`. The row's place is layout.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

// The client's own part is the commit the run builds from, so it is read, not pinned.
const STAMP = /^\S+ \/\/ testbed( \/\/ \d{4}-\d{2}-\d{2} \d{2}:\d{2}Z)?$/;
const stamp = () => until(() => document.querySelector<HTMLElement>(".build-stamp"), "the build stamp");

async function named() {
  const shown = await stamp();
  await until(() => STAMP.test(shown.textContent ?? ""), "the stamp to name the daemon");
  expect(shown.getAttribute("aria-hidden"), "a screen reader skips it").toBe("true");
  expect(document.querySelectorAll(".build-stamp"), "one stamp").toHaveLength(1);
}

it("Seats and an open seat both show the build stamp", async () => {
  bed = await startBed();
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /this Mac/ }));
  await screen.findByRole("region", { name: "Seats", exact: true });
  await named();

  await bed.openSeat(SEATS.imp);
  await named();
});
