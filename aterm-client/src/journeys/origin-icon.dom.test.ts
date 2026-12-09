// COI-3504: a small icon says where a seat started. Unknown shows none.
import { afterEach, expect, it } from "vitest";
import { screen, SEATS, startBed, until, type Bed } from "./bed.ts";
import type { SessionSpec } from "../../testbed/mock-daemon.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (name: string, identity: string, extra: Partial<SessionSpec> = {}): SessionSpec => ({
  name: `eng-platform-${name}`,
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
const SESSIONS = [
  { ...seat("imp", SEATS.imp.name, { role: "frontend-eng", origin: "window" }), name: SEATS.imp.id },
  seat("win00001", "Window-Ox", { origin: "window" }),
  seat("head0001", "Headless-Ox", { origin: "headless" }),
  seat("unknown1", "Unknown-Ox"),
];
const WINDOW = "started in a terminal window";
const NONE = "started with no window";

const row = (name: string) => until(() => screen.queryAllByRole("tab", { name: new RegExp(name) })[0], `${name}'s row`);

for (const device of ["desktop", "phone"] as const) {
  it(`each row carries its icon with a label, and a seat with no field carries none, on a ${device}`, async () => {
    bed = await startBed({ device, sessions: SESSIONS });
    await bed.openSeat(SEATS.imp);
    await bed.openList();
    const windowed = await row("Window-Ox");
    expect(windowed.getAttribute("aria-label") ?? windowed.textContent).toMatch(new RegExp(WINDOW));
    expect(windowed.querySelector("svg.origin")?.getAttribute("data-origin")).toBe("window");
    const headless = await row("Headless-Ox");
    expect(headless.getAttribute("aria-label") ?? headless.textContent).toMatch(new RegExp(NONE));
    expect(headless.querySelector("svg.origin")?.getAttribute("data-origin")).toBe("headless");
    const unknown = await row("Unknown-Ox");
    expect(unknown.querySelector("svg.origin"), "unknown shows no icon").toBeNull();
    expect(unknown.getAttribute("aria-label") ?? "").not.toMatch(/started/);
  });

  it(`the open seat's header carries the icon too, and it follows a switch, on a ${device}`, async () => {
    bed = await startBed({ device, sessions: SESSIONS });
    await bed.openSeat(SEATS.imp);
    const shown = () => document.querySelector(device === "phone" ? ".switcher svg.origin" : "header svg.origin");
    await until(() => shown()?.getAttribute("data-origin") === "window", "the window icon on the header");
    await bed.switchSeat({ id: "eng-platform-head0001", name: "Headless-Ox" } as unknown as Parameters<typeof bed.switchSeat>[0]);
    await until(() => shown()?.getAttribute("data-origin") === "headless", "the headless icon on the header");
    expect(shown()?.getAttribute("aria-label") ?? shown()?.querySelector("title")?.textContent).toBe(NONE);
  });
}
