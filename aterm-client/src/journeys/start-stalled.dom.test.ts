// a seat parked at a screen before its input box, such as the launcher's update prompt,
// reads as waiting there and never as working (COI-5390). A start still inside the
// daemon's grace reads as working, as it always did.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
});

const seat = (n: string, identity: string, stateSeconds: number, tui?: string) => ({
  name: `eng-platform-${n}`, role: "eng-platform", identity, seat: "claude", ready: false, bracketed_paste: true, kai_drafting: false,
  pending: 0, scene: "blank", state: "starting", ref: n.padEnd(8, "0").slice(0, 8), background: 0, state_seconds: stateSeconds,
  ...(tui ? { tui } : {}),
});

it("says a seat held past the start grace is waiting at its start screen, and a fresh start is working", async () => {
  bed = await startBed({ sessions: [seat("park0001", "Parked-Ox", 21 * 3600), seat("new00001", "Fresh-Ox", 20)] as never });
  await bed.load();
  fireEvent.click(await bed.host());
  const home = await until(() => screen.queryByRole("region", { name: "Seats" }), "the overview");
  const row = (name: string) => within(home).getAllByRole("listitem").find((each) => each.textContent?.includes(name))!;
  await until(() => within(home).queryAllByRole("listitem").length === 2, "both rows");
  expect(row("Parked-Ox").textContent).toContain("waiting at its start screen");
  expect(row("Parked-Ox").textContent).not.toMatch(/working/i);
  expect(row("Fresh-Ox").textContent).toMatch(/working/i);
});

it("groups a stalled start under Needs you and stops the open composer working, while a fresh start keeps both", async () => {
  bed = await startBed({ sessions: [seat("park0001", "Parked-Ox", 21 * 3600), seat("new00001", "Fresh-Ox", 20)] as never });
  await bed.load();
  fireEvent.click(await bed.host());
  const home = await until(() => screen.queryByRole("region", { name: "Seats" }), "the overview");
  await until(() => within(home).queryAllByRole("listitem").length === 2, "both rows");
  const group = (key: string) => home.querySelector<HTMLElement>(`section.group[data-group="${key}"]`);
  // The heading and the row say the same thing.
  expect(group("needs")?.textContent).toContain("Parked-Ox");
  expect(group("needs")?.textContent).toContain("waiting at its start screen");
  expect(group("working")?.textContent).not.toContain("Parked-Ox");
  expect(group("working")?.textContent).toContain("Fresh-Ox");

  const open = (name: string) => fireEvent.click(within(home).getAllByRole("button").find((each) => each.getAttribute("aria-label")?.includes(name))!);
  const ring = () => document.querySelector('.field[data-working="true"]');
  open("Parked-Ox");
  await until(() => document.querySelector("#composer-input"), "the composer");
  expect(ring(), "a stalled seat's field shows the working ring").toBeNull();
  expect(document.querySelector("#composer-working"), "a stalled seat's field says it is working").toBeNull();
});

it("names the update prompt when the daemon found a seat parked there, within a minute of its start", async () => {
  bed = await startBed({ sessions: [seat("upd00001", "Update-Ox", 60, "update_prompt"), seat("slow0001", "Slow-Ox", 60, "starting")] as never });
  await bed.load();
  fireEvent.click(await bed.host());
  const home = await until(() => screen.queryByRole("region", { name: "Seats" }), "the overview");
  const row = (name: string) => within(home).getAllByRole("listitem").find((each) => each.textContent?.includes(name))!;
  await until(() => within(home).queryAllByRole("listitem").length === 2, "both rows");
  expect(row("Update-Ox").textContent).toContain("waiting at the update prompt");
  expect(row("Slow-Ox").textContent).toMatch(/working/i);
  expect(row("Slow-Ox").textContent).not.toContain("update prompt");
  const group = home.querySelector<HTMLElement>('section.group[data-group="needs"]');
  expect(group?.textContent).toContain("Update-Ox");
});
