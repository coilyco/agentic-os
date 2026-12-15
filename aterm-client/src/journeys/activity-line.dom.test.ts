// COI-3340: the line a seat writes about its work. It is flagged once old. With none,
// the last reply or the state stands in. Two lines are layout, not drawn in jsdom.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";
import type { SessionSpec } from "../testing/mock-daemon.ts";

let bed: Bed;
afterEach(() => bed.stop());

const LONG = "Checking whether a card's text box keeps focus on a phone"; // 57, the daemon's cap
const OLD = "Waiting for the daemon to come back after its restart";
const seat = (name: string, identity: string, extra: Partial<SessionSpec>): SessionSpec => ({
  name,
  role: "eng-platform",
  identity,
  seat: "claude",
  ready: true,
  bracketed_paste: true,
  kai_drafting: false,
  pending: 0,
  scene: "claude-idle",
  ...extra,
});

const rowOf = (identity: string) => [...document.querySelectorAll<HTMLElement>('[role="tab"]')].find((each) => each.textContent?.includes(identity));

async function listed(device: "desktop" | "phone") {
  bed = await startBed({ device });
  bed.mock.addSession(seat("eng-platform-fresh-ox", "Fresh-Ox", { activity: LONG, activity_age_seconds: 40 }));
  bed.mock.addSession(seat("eng-platform-stale-ox", "Stale-Ox", { activity: OLD, activity_age_seconds: 3 * 3600 + 120 }));
  await bed.openSeat(SEATS.imp);
  await bed.openList();
}

it.each(["desktop", "phone"] as const)("a seat's line is on its row, an old one says how old, and none carries no age, on a %s", async (device) => {
  await listed(device);
  const fresh = await until(() => screen.queryAllByRole("tab", { name: /Fresh-Ox.*says Checking whether/ })[0], "Fresh-Ox's row with its line");
  expect(fresh.querySelector(".summary .words")?.textContent).toBe(LONG);
  expect(fresh.querySelector(".age"), "a recent line carries no age").toBeNull();

  const stale = await until(() => screen.queryAllByRole("tab", { name: /Stale-Ox.*set 3h ago/ })[0], "Stale-Ox's row with its age");
  expect(stale.querySelector(".summary")?.getAttribute("data-stale")).toBe("true");
  expect(stale.querySelector(".age")?.textContent, "an old line says how old").toBe("3h ago");

  const none = await until(() => rowOf(SEATS.beetle.name), "a row for a seat that sent none");
  expect(none.querySelector(".summary .age"), "no line of its own, so no age").toBeNull();
  expect(none.getAttribute("aria-label")).not.toContain("says ");
});

it("a phone's overview row carries the line", async () => {
  bed = await startBed({ device: "phone" });
  bed.mock.addSession(seat("eng-platform-fresh-ox", "Fresh-Ox", { activity: LONG, activity_age_seconds: 40 }));
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  const seats = await screen.findByRole("region", { name: "Seats" });
  const row = await until(() => [...seats.querySelectorAll<HTMLElement>("button")].find((each) => each.textContent?.includes("Fresh-Ox")), "Fresh-Ox on the overview");
  expect(row.querySelector(".summary .words")?.textContent).toBe(LONG);
});
