// COI-4135 and COI-4050: what acts on a row is an icon inside it that keeps its words as
// its name. A sidebar row has no pin and no Close, and a phone hears a Close's answer.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (n: string, identity: string, extra: Record<string, unknown> = {}) => ({
  name: `eng-platform-${n}`,
  role: "eng-platform",
  identity,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
  state: "idle",
  ref: n,
  background: 0,
  ...extra,
});
const SESSIONS = [
  seat("calm0001", "Calm-Ox"),
  seat("push0001", "Push-Ox", { unpushed: true }),
] as never;

const overview = async (options: Parameters<typeof startBed>[0]) => {
  bed = await startBed(options);
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /this Mac/ }));
  await screen.findByRole("heading", { name: "Seats", level: 1 });
};
const card = (identity: string) =>
  until(() => [...document.querySelectorAll<HTMLElement>("li.row")].find((each) => each.textContent?.includes(identity)), `${identity}'s card`);

it.each(["desktop", "phone"] as const)("gives a Done card an icon that asks before it closes, on a %s", async (device) => {
  await overview({ device, sessions: SESSIONS });
  const row = await card("Calm-Ox");
  const button = await until(() => within(row).queryByRole("button", { name: "Close Calm-Ox" }), "Close on the card");
  expect(button.textContent?.trim(), "an icon, with no word on the face").toBe("");
  expect(button.querySelector('svg[data-icon="close"]')).not.toBeNull();
  fireEvent.click(button);
  expect(bed.mock.closes, "one tap closes nothing").toEqual([]);
  fireEvent.click(within(await card("Calm-Ox")).getByRole("button", { name: "Close it" }));
  await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
});

it("says a refused Close on a phone, where no sidebar list is beside the overview", async () => {
  await overview({ device: "phone", sessions: SESSIONS });
  const row = await card("Push-Ox");
  fireEvent.click(await until(() => within(row).queryByRole("button", { name: "Close Push-Ox" }), "Close"));
  fireEvent.click(within(row).getByRole("button", { name: "Close it" }));
  await screen.findByText(/Not closed\. Push-Ox holds commits on no remote\./);
  fireEvent.click(screen.getByRole("button", { name: "Close anyway" }));
  await expect.poll(() => bed.mock.forced).toEqual(["eng-platform-push0001@push0001"]);
});

it("names a dead seat's two icons by the seat, and Reopen reopens it", async () => {
  await overview({ deadSeats: 1 });
  const row = await card("Dead-1");
  within(row).getByRole("button", { name: "Close Dead-1, off the Dead list" });
  fireEvent.click(within(row).getByRole("button", { name: "Reopen Dead-1" }));
  await expect.poll(() => bed.mock.reopens).toEqual(["eng-platform-dead-1@d0000001"]);
});

it.each(["desktop", "phone"] as const)("leaves a sidebar row as the way in, with Duplicate and no pin or Close, on a %s", async (device) => {
  bed = await startBed({ device, sessions: [...(SESSIONS as unknown[]), { ...seat("imp00001", SEATS.imp.name), name: SEATS.imp.id }] as never });
  await bed.openSeat(SEATS.imp);
  await bed.openList();
  const row = await until(() => [...document.querySelectorAll<HTMLElement>(".seat-row")].find((each) => each.textContent?.includes("Calm-Ox")), "Calm-Ox's row");
  expect(within(row).queryByRole("button", { name: "Pin to the top" })).toBeNull();
  expect(within(row).queryByRole("button", { name: /^Close/ })).toBeNull();
  within(row).getByRole("button", { name: "Duplicate this seat" });
});
