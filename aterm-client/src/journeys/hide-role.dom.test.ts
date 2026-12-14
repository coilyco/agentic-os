// COI-3346: switch a role off in Settings and its quiet seats leave the list. A seat that
// asks, is pinned or is open stays, a note counts the hidden, a reload keeps the choice.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seat = (name: string, role: string, identity: string) =>
  ({ name: `${role}-${name}`, role, identity, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" }) as never;
const engineers = Array.from({ length: 12 }, (_, n) => seat(`e${String(n + 1).padStart(2, "0")}`, "eng-platform", `Eng-${n + 1}`));
const SESSIONS = [
  { ...(seat("imp", "frontend-eng", SEATS.imp.name) as object), name: SEATS.imp.id },
  ...engineers,
  seat("d1", "prod-director", "Dir-1"),
  seat("d2", "prod-director", "Dir-2"),
] as never;
const ask = {
  type: "ask",
  ask: { id: "ask-1", session: "eng-platform-e05", header: "Scope", question: "Merge it?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
};

const shown = () => bed.listed();
const hiddenEngineers = () => shown().filter((id) => id.startsWith("eng-platform-"));
const settings = () => screen.queryByRole("region", { name: "Settings" });
const note = (text: string) => screen.queryAllByRole("status").find((each) => each.textContent?.includes(text));
// A phone's list is a sheet over the seat, and Settings is its own page: Back returns.
async function openSettings(): Promise<HTMLElement> {
  if (bed.device === "phone") {
    await bed.openList();
    fireEvent.click(await until(() => screen.queryByRole("button", { name: "Settings" }), "the Settings entry"));
  } else {
    const nav = await screen.findByRole("navigation", { name: "Hosts and sessions" });
    fireEvent.click(within(nav).getByRole("button", { name: "Settings" }));
  }
  return until(settings, "the Settings page");
}
const roleSwitch = (page: HTMLElement) => until(() => within(page).queryByRole<HTMLInputElement>("switch", { name: /Platform Engineer/ }), "the Platform Engineer switch");
async function hideEngineers(): Promise<void> {
  const page = await openSettings();
  fireEvent.click(await roleSwitch(page));
  fireEvent.click(within(page).getByRole("button", { name: "Back" }));
  await until(() => !settings(), "Settings to go");
  await bed.openList();
}

it.each(["desktop", "phone"] as const)("leaves the engineers out, keeps the one holding a question, and counts the rest, on a %s", async (device) => {
  bed = await startBed({ device, sessions: SESSIONS });
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ask);
  await hideEngineers();
  await until(() => note("11 seats are hidden."), "the count of hidden seats");
  const left = shown();
  expect(hiddenEngineers().length, "only the engineer asking stays").toBe(1);
  expect(left, "the engineer asking stays").toContain("eng-platform-e05");
  expect(left, "the directors stay").toEqual(expect.arrayContaining(["prod-director-d1", "prod-director-d2"]));
});

it("keeps the choice after a reload, and Show them brings every engineer back", async () => {
  bed = await startBed({ sessions: SESSIONS });
  await bed.openSeat(SEATS.imp);
  await hideEngineers();
  await until(() => note("12 seats are hidden."), "the count of hidden seats");
  await bed.reload();
  await screen.findByRole("heading", { name: "Seats", level: 1 });
  await until(() => note("12 seats are hidden."), "still hidden after a reload");
  fireEvent.click(await until(() => screen.queryAllByRole("button", { name: "Show them" })[0], "Show them"));
  await until(() => hiddenEngineers().length === 12 || null, "every engineer back");
  // Settings holds the switch, and it follows the button.
  fireEvent.click(screen.getAllByRole("button", { name: "Settings" })[0]!);
  expect((await roleSwitch(await until(settings, "Settings"))).checked, "the switch is back on").toBe(true);
});

it("keeps a pinned seat of a hidden role in the list", async () => {
  bed = await startBed({ sessions: SESSIONS });
  await bed.openSeat(SEATS.imp);
  await bed.switchSeat({ id: "eng-platform-e03", name: "Eng-3" } as never);
  const panel = await bed.seatMenu();
  fireEvent.click(await until(() => within(panel).queryByRole("button", { name: "Pin to the top" }), "Pin"));
  await hideEngineers();
  await until(() => note("11 seats are hidden."), "the count of hidden seats");
  expect(shown()).toContain("eng-platform-e03");
});
