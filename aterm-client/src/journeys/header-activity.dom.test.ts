// a seat's activity line sits under its name in the left sidebar. The
// top band between the sidebars holds nothing a person sees. Layout is not checked here.
import { afterEach, expect, it } from "vitest";
import { screen, startBed, until, type Bed, type Seat } from "./bed.ts";
import type { SessionSpec } from "../testing/mock-daemon.ts";

let bed: Bed;
afterEach(() => bed.stop());

const LONG = "Checking whether a card's text box keeps focus on a phone";
const seat = (name: string, identity: string, extra: Record<string, unknown>) =>
  ({ name, role: "eng-platform", identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle", ...extra }) as unknown as SessionSpec;
const FRESH = seat("eng-platform-fresh-ox", "Fresh-Ox", { activity: LONG, activity_age_seconds: 40 });
const STALE = seat("eng-platform-stale-ox", "Stale-Ox", { activity: "Waiting for the daemon to come back", activity_age_seconds: 3 * 3600 + 60 });
const NONE = seat("eng-platform-none-ox", "None-Ox", {});
// Its line was set two minutes ago and its state began half a minute ago.
const MOVED = seat("eng-platform-moved-ox", "Moved-Ox", { activity: "Running the gate", activity_age_seconds: 150, state_seconds: 30 });
const SESSIONS = [FRESH, STALE, NONE, MOVED];

const row = (name: string) => document.querySelector<HTMLElement>(`#tab-session-${name}`);
const line = (name: string) => row(name)?.querySelector<HTMLElement>(".summary") ?? null;
const open = (identity: string, name: string) => bed.openSeat({ id: name, name: identity } as unknown as Seat);

it("shows a fresh line on the seat's row, and follows the seat", async () => {
  bed = await startBed({ sessions: SESSIONS });
  await open("Fresh-Ox", "eng-platform-fresh-ox");
  const found = await until(() => line(FRESH.name), "the activity line");
  expect(found.querySelector(".words")?.textContent).toBe(LONG);
  expect(found.getAttribute("data-stale")).toBe("false");
  bed.mock.addSession({ ...FRESH, activity: "Running the gate", activity_age_seconds: 1 } as SessionSpec);
  await until(() => line(FRESH.name)?.querySelector(".words")?.textContent === "Running the gate", "the line to update with no reload");
});

it("leaves the top band empty but for a heading a screen reader hears", async () => {
  bed = await startBed({ sessions: SESSIONS });
  await open("Fresh-Ox", "eng-platform-fresh-ox");
  const heading = await until(() => screen.queryByRole("heading", { name: "Fresh-Ox", level: 1 }), "the seat's name");
  expect(heading.className).toContain("visually-hidden");
  const header = heading.closest("header")!;
  // The notice stack lives in the band (COI-5263) and shows nothing while it is empty.
  const others = [...header.children].filter((child) => child !== heading && !child.matches(".stack:not(.filled)"));
  expect(others, "something else is in the band").toEqual([]);
});

it("says how old an old line is, and a seat with none says its state", async () => {
  bed = await startBed({ sessions: SESSIONS });
  await open("Stale-Ox", "eng-platform-stale-ox");
  const stale = await until(() => line(STALE.name), "the stale line");
  expect(stale.getAttribute("data-stale")).toBe("true");
  expect(stale.querySelector(".age")?.textContent).toBe("3h ago");
  expect(line(MOVED.name)?.querySelector(".age")?.textContent).toBe("2m ago");
  expect(line(MOVED.name)?.getAttribute("data-stale"), "a line from before the present state is current").toBe("true");
  expect(line(NONE.name)?.getAttribute("data-tone"), "no line of its own, so its state").toBe("quiet");
  expect(line(NONE.name)?.querySelector(".age")).toBeNull();
});
