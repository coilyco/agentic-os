// COI-3787: an idle seat offers Reload connectors in its own view, asks once, and says
// what the daemon answered, with no terminal on the path.
import { afterEach, expect, it } from "vitest";
import { fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("asks first, reloads the seat by its ref, and says it is back", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  const name = `Reload connectors for ${SEATS.imp.name}`;
  const reload = () => within(panel).queryByRole("button", { name });
  expect(reload(), "a seat the daemon has not read idle offers no reload").toBeNull();
  bed.mock.patchSession(SEATS.imp.id, { tui: "idle", ref: "imp00001" });
  fireEvent.click(await until(reload, "Reload connectors"));
  await until(() => within(panel).queryByRole("group", { name: `Reload ${SEATS.imp.name}?` }), "the question");
  fireEvent.click(within(panel).getByRole("button", { name: "Reload" }));
  await expect.poll(() => bed.mock.reloads).toEqual([`${SEATS.imp.id}@imp00001`]);
  await until(() => within(panel).queryByRole("status")?.textContent === `${SEATS.imp.id} is back on its conversation and idle.` || null, "the answer");
});
