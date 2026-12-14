// COI-3488: a fully idle seat shows Close on its row and in its own view. A seat that
// works, waits on background work, asks, holds a message or is silent about it does not.
// A Done card's Close icon and the unpushed refusal are in row-actions.dom.test.ts.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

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
  ref: `${n.padEnd(8, "0")}`.slice(0, 8),
  background: 0,
  ...extra,
});
const SESSIONS = ([
  seat("calm0001", "Calm-Ox"),
  seat("busy0001", "Busy-Ox", { state: "busy" }),
  seat("ci000001", "Ci-Ox", { background: 1 }),
  (({ background: _b, ...rest }) => rest)(seat("silent01", "Silent-Ox")),
  seat("queued01", "Queued-Ox", { pending: 1 }),
  seat("asks0001", "Asks-Ox"),
  seat("draft001", "Draft-Ox", { refuse_close: "Draft-Ox holds the operator's unsent draft. Close it with --force." }),
] as unknown) as never;
const ask = {
  type: "ask",
  ask: { id: "ask-1", session: "eng-platform-asks0001", header: "Scope", question: "Merge it?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
};

const card = (identity: string) => [...document.querySelectorAll<HTMLElement>("li.row")].find((each) => each.textContent?.includes(identity));
const closeButtons = () => screen.queryAllByRole("button", { name: /^Close [A-Z][a-z]+-Ox$/ });
const status = (pattern: RegExp) => screen.queryAllByRole("status").find((each) => pattern.test(each.textContent ?? ""));
async function overview(device: "desktop" | "phone" = "desktop"): Promise<void> {
  bed = await startBed({ device, sessions: SESSIONS });
  await bed.reload();
  fireEvent.click(await screen.findByRole("tab", { name: /^this Mac/ }));
  await screen.findByRole("heading", { name: "Seats", level: 1 });
}
const closeOf = (name: string) => until(() => within(card(name) ?? document.body).queryByRole("button", { name: `Close ${name}` }), `Close on ${name}`);

it("shows Close on the seats that are fully idle and no others", async () => {
  await overview();
  await until(() => card("Asks-Ox"), "the seats listed");
  bed.mock.push(ask);
  await until(() => (card("Asks-Ox") && !screen.queryByRole("button", { name: "Close Asks-Ox" }) ? true : null), "Asks-Ox to lose its Close");
  for (const name of ["Calm-Ox", "Draft-Ox"]) expect(screen.queryByRole("button", { name: `Close ${name}` })).not.toBeNull();
  for (const name of ["Busy-Ox", "Ci-Ox", "Silent-Ox", "Queued-Ox", "Asks-Ox"]) expect(screen.queryByRole("button", { name: `Close ${name}` }), `${name} is not fully idle`).toBeNull();
});

it("asks first, Keep leaves the seat, and Close it ends it by name and ref and says how to bring it back", async () => {
  await overview();
  fireEvent.click(await closeOf("Calm-Ox"));
  await screen.findByRole("group", { name: "Close Calm-Ox?" });
  expect(bed.mock.closes, "one tap closes nothing").toEqual([]);
  fireEvent.click(screen.getByRole("button", { name: "Keep" }));
  fireEvent.click(await closeOf("Calm-Ox"));
  fireEvent.click(await screen.findByRole("button", { name: "Close it" }));
  await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
  await until(() => !card("Calm-Ox") || null, "the card to go");
  await until(() => status(/Closed Calm-Ox\. Reopen it to pick its conversation up again, or start Platform Engineer fresh from Start\./), "the closing note");
});

it("says the daemon's refusal and keeps the seat", async () => {
  await overview();
  fireEvent.click(await closeOf("Draft-Ox"));
  fireEvent.click(await screen.findByRole("button", { name: "Close it" }));
  await until(() => status(/Not closed\. Draft-Ox holds the operator's unsent draft/), "the refusal");
  expect(card("Draft-Ox")).toBeDefined();
});

it("brings a closed seat back under a fresh name with Reopen, and opens it", async () => {
  await overview();
  fireEvent.click(await closeOf("Calm-Ox"));
  fireEvent.click(await screen.findByRole("button", { name: "Close it" }));
  fireEvent.click(await screen.findByRole("button", { name: "Reopen" }));
  await expect.poll(() => bed.mock.reopens).toEqual(["eng-platform-calm0001@calm0001"]);
  await screen.findByRole("heading", { name: "Calm-Ox", level: 1 });
});

it("gives a fully idle seat the same Close in its own view, on a desktop", async () => {
  await overview();
  fireEvent.click(await until(() => screen.queryAllByRole("tab", { name: /Calm-Ox/ })[0], "Calm-Ox's tab"));
  await screen.findByRole("heading", { name: "Calm-Ox", level: 1 });
  const own = within(await bed.seatMenu()).getByRole("button", { name: "Close Calm-Ox" });
  fireEvent.click(own);
  fireEvent.click(await screen.findByRole("button", { name: "Close it" }));
  await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
});

// COI-3913: on a phone no Close row sits under the header. Close is in the seat sidebar
// (COI-4088), and a bottom sheet asks, with Keep as the default.
async function phoneSheet(name: string): Promise<HTMLElement> {
  await overview("phone");
  fireEvent.click(await until(() => [...document.querySelectorAll<HTMLElement>("li.row button")].find((each) => each.textContent?.includes(name) && !/^Close/.test(each.getAttribute("aria-label") ?? "")), `${name}'s way in`));
  await screen.findByRole("heading", { name, level: 1 });
  expect(within(document.querySelector("header")!).queryByRole("button", { name: /^Close/ }), "a Close row under the header").toBeNull();
  fireEvent.click(within(await bed.seatMenu()).getByRole("button", { name: `Close ${name}` }));
  return until(() => screen.queryByRole("dialog", { name: `Close ${name}?` }), "the sheet");
}

it("asks in a sheet with Keep first in the seat sidebar, on a phone", async () => {
  const sheet = await phoneSheet("Calm-Ox");
  await until(() => document.activeElement === within(sheet).getByRole("button", { name: "Keep" }) || null, "Keep to hold focus");
  expect(bed.mock.closes, "the sidebar entry closes nothing by itself").toEqual([]);
  fireEvent.click(document.activeElement!);
  await until(() => !screen.queryByRole("dialog", { name: "Close Calm-Ox?" }) || null, "the sheet to go");
  expect(bed.mock.closes, "Keep closes nothing").toEqual([]);
  fireEvent.click(within(await bed.seatMenu()).getByRole("button", { name: "Close Calm-Ox" }));
  const again = await until(() => screen.queryByRole("dialog", { name: "Close Calm-Ox?" }), "the sheet");
  fireEvent.click(within(again).getByRole("button", { name: "Close" }));
  await expect.poll(() => bed.mock.closes).toEqual(["eng-platform-calm0001@calm0001"]);
});

it("says in the sheet why the daemon refused, on a phone", async () => {
  const sheet = await phoneSheet("Draft-Ox");
  fireEvent.click(within(sheet).getByRole("button", { name: "Close" }));
  await until(() => within(sheet).queryByRole("alert")?.textContent?.includes("Draft-Ox holds the operator's unsent draft") || null, "the refusal");
  fireEvent.click(within(sheet).getByRole("button", { name: "Dismiss" }));
  await until(() => !screen.queryByRole("dialog", { name: "Close Draft-Ox?" }) || null, "the sheet to go");
  expect(screen.queryByRole("heading", { name: "Draft-Ox", level: 1 })).not.toBeNull();
});
