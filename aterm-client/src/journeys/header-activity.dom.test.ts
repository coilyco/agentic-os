// COI-3519: the open seat's top bar carries its activity line under its name on a screen
// wide enough for it. A phone's bar keeps its one row, so the terminal keeps every row.
// One line tall and under the name are layout, so only what the line says is checked.
import { afterEach, expect, it } from "vitest";
import { screen, startBed, until, type Bed, type Seat } from "./bed.ts";
import type { SessionSpec } from "../../testbed/mock-daemon.ts";

let bed: Bed;
afterEach(() => bed.stop());

const LONG = "Checking whether a card's text box keeps focus on a phone";
const seat = (name: string, identity: string, extra: Record<string, unknown>) =>
  ({ name, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle", ...extra }) as unknown as SessionSpec;
const FRESH = seat("eng-platform-fresh-ox", "Fresh-Ox", { activity: LONG, activity_age_seconds: 40 });
const STALE = seat("eng-platform-stale-ox", "Stale-Ox", { activity: "Waiting for the daemon to come back", activity_age_seconds: 3 * 3600 });
const NONE = seat("eng-platform-none-ox", "None-Ox", {});
// Its line was set two minutes ago and its state began half a minute ago.
const MOVED = seat("eng-platform-moved-ox", "Moved-Ox", { activity: "Running the gate", activity_age_seconds: 120, state_seconds: 30 });
const SESSIONS = [FRESH, STALE, NONE, MOVED];

const line = () => document.querySelector<HTMLElement>("header .name-block .activity");
const open = (identity: string, name: string) => bed.openSeat({ id: name, name: identity } as unknown as Seat);

it("shows a fresh line under the name, whole in its title, and follows the seat", async () => {
  bed = await startBed({ sessions: SESSIONS });
  await open("Fresh-Ox", "eng-platform-fresh-ox");
  const found = await until(line, "the activity line");
  expect(found.querySelector(".line")?.textContent).toBe(LONG);
  expect(found.getAttribute("title")).toBe(LONG);
  expect(found.getAttribute("data-stale")).toBe("false");
  bed.mock.addSession({ ...FRESH, activity: "Running the gate", activity_age_seconds: 1 } as SessionSpec);
  await until(() => line()?.querySelector(".line")?.textContent === "Running the gate", "the line to update with no reload");
});

it("keeps a phone's bar to its one row, with no activity line", async () => {
  bed = await startBed({ sessions: SESSIONS, device: "phone" });
  await open("Fresh-Ox", "eng-platform-fresh-ox");
  await until(() => screen.queryByRole("heading", { name: "Fresh-Ox", level: 1 }), "the seat's name");
  expect(line(), "a phone's bar kept its one row").toBeNull();
  expect(document.querySelector(".switcher .activity")).toBeNull();
});

it("says how old an old line is, and leaves no box for a seat with none", async () => {
  bed = await startBed({ sessions: SESSIONS });
  await open("Stale-Ox", "eng-platform-stale-ox");
  const stale = await until(line, "the stale line");
  expect(stale.getAttribute("data-stale")).toBe("true");
  expect(stale.querySelector(".age")?.textContent).toBe("3h ago");
  expect(stale.getAttribute("title")).toMatch(/\(set 3h ago\)/);

  await bed.switchSeat({ id: "eng-platform-moved-ox", name: "Moved-Ox" } as unknown as Seat);
  await until(() => line()?.querySelector(".age")?.textContent === "2m ago", "the moved seat's line");
  expect(line()?.getAttribute("data-stale"), "a line from before the present state is current").toBe("true");

  await bed.switchSeat({ id: "eng-platform-none-ox", name: "None-Ox" } as unknown as Seat);
  await until(() => screen.queryByRole("heading", { name: "None-Ox", level: 1 }), "the seat's name");
  expect(line(), "a box with no line").toBeNull();
});
