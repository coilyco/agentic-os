// a seat held by its usage limit offers Resume once the reset has passed, and a switch,
// off by default, has the daemon do the same by itself.
import { afterEach, expect, it } from "vitest";
import { fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const past = () => new Date(Date.now() - 60_000).toISOString();
const ahead = () => new Date(Date.now() + 3_600_000).toISOString();

it("offers Resume only once the limit is over, and the tap sends continue through compose", async () => {
  bed = await startBed({ compose: true, autoResume: true });
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  const resume = () => within(panel).queryByRole("button", { name: `Resume ${SEATS.imp.name}` });
  expect(resume(), "a seat with no limit offers no resume").toBeNull();
  bed.mock.patchSession(SEATS.imp.id, { limit: { until: ahead() } });
  await until(() => within(panel).queryByRole("button", { name: /Resume when the limit is over/ }), "the switch");
  expect(resume(), "a limit still ahead offers no resume").toBeNull();
  bed.mock.patchSession(SEATS.imp.id, { limit: { until: past(), over: true } });
  fireEvent.click(await until(resume, "Resume"));
  const sent = await until(() => bed.mock.composes[0], "the compose frame", 10_000);
  expect(sent.body).toBe("continue");
  expect(sent.session).toBe(SEATS.imp.id);
  expect(bed.mock.autoResumes, "the tap changes no switch").toEqual([]);
});

it("keeps the switch off until it is turned on, and sends it to the daemon both ways", async () => {
  bed = await startBed({ compose: true, autoResume: true });
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  const toggle = () => within(panel).getByRole("button", { name: /Resume when the limit is over/ });
  expect(toggle().getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(toggle());
  await expect.poll(() => bed.mock.autoResumes).toEqual([{ session: SEATS.imp.id, on: true }]);
  await until(() => (toggle().getAttribute("aria-pressed") === "true" ? true : null), "the switch on");
  fireEvent.click(toggle());
  await expect.poll(() => bed.mock.autoResumes.at(-1)).toEqual({ session: SEATS.imp.id, on: false });
});

it("offers the tap but no switch from a daemon that does not know the switch", async () => {
  bed = await startBed({ compose: true });
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  bed.mock.patchSession(SEATS.imp.id, { limit: { until: past(), over: true } });
  await until(() => within(panel).queryByRole("button", { name: `Resume ${SEATS.imp.name}` }), "Resume");
  expect(within(panel).queryByRole("button", { name: /when the limit is over/ })).toBeNull();
});
