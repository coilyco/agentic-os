// COI-3690: a sent message shows in the transcript at once, marked pending, and becomes
// the real entry with no copy beside it. One the seat never takes says so.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
let pump: ReturnType<typeof setInterval> | undefined;
beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
});
afterEach(async () => {
  clearInterval(pump);
  await bed.stop();
  vi.useRealTimers();
});

const imp = SEATS.imp.id;
const history = [
  { id: "p1", kind: "prompt", text: "Why is the stripe wrong?", at: "2026-11-10T21:00:00Z" },
  { id: "r1", kind: "reply", text: "A folded row breaks it.", complete: true, at: "2026-11-10T21:00:02Z" },
];
const sendingRow = () => document.querySelector<HTMLElement>('[data-row^="sending-"]');
const mine = (words: string) => [...document.querySelectorAll(".transcript .turn.me")].filter((turn) => turn.textContent?.includes(words));
const transcriptHas = (words: string) => until(() => document.querySelector(".transcript")?.textContent?.includes(words), `"${words}" in the transcript`, 8000);
const working = () => document.querySelector('.field[data-working="true"]');

/** Moves fake time on, letting the mock's replies arrive in real time between steps. */
async function advance(ms: number): Promise<void> {
  for (let left = ms; left > 0; left -= 1000) {
    await vi.advanceTimersByTimeAsync(Math.min(left, 1000));
    await pause(15);
  }
}

let device: Device;
async function openTranscript(on: Device = "desktop"): Promise<void> {
  device = on;
  bed = await startBed({ device, transcript: true });
  bed.mock.setTranscript(imp, history);
  await bed.openSeat(SEATS.imp);
  if (device === "desktop") await bed.pickView("Focus");
  await transcriptHas("A folded row breaks it.");
}

async function send(words: string): Promise<void> {
  const field = document.querySelector<HTMLTextAreaElement>("#composer-input")!;
  fireEvent.input(field, { target: { value: words } });
  // A working seat shows Stop there until the field holds words.
  fireEvent.click(await until(() => document.querySelector<HTMLButtonElement>("form.composer button.primary:enabled"), "Send"));
  await until(() => sendingRow()?.textContent?.includes(words.split("\n")[0]!), "the pending entry");
}

/** Past the 30 s mark, until the entry reads unsent. */
async function untilUnsent(): Promise<void> {
  await advance(31_000);
  for (let tries = 0; tries < 30 && sendingRow()?.dataset.state !== "unsent"; tries++) await advance(1000);
  expect(sendingRow()?.dataset.state).toBe("unsent");
  await until(() => within(sendingRow()!).queryByRole("alert")?.textContent?.includes("Not in the transcript yet"), "the warning");
}

const take = (id: string, text: string) => bed.mock.appendTranscript(imp, [{ id, kind: "prompt", text, at: new Date().toISOString() }]);
const settled = () => until(() => !sendingRow(), "the pending entry to go", 8000);

it.each(["desktop", "phone"] as const)("shows a sent message as pending, then once as the real entry, on a %s", async (on) => {
  await openTranscript(on);
  await send("ship the stripe fix");
  expect(sendingRow()!.textContent).toContain("Sending.");
  // The harness writes it. The next read carries it, and the entry goes with it.
  take("p2", "ship the stripe fix");
  await settled();
  expect(mine("ship the stripe fix"), "the message shows once").toHaveLength(1);
  expect(document.querySelectorAll('[data-row="p2"]')).toHaveLength(1);
});

it("keeps a message the seat never takes visibly unsent, and a late prompt still settles it", async () => {
  await openTranscript();
  await send("did you get this");
  expect(sendingRow()!.dataset.state).toBe("pending");
  await untilUnsent();
  expect(within(sendingRow()!).getByRole("button", { name: "Dismiss" })).toBeTruthy();
  take("p3", "did you get this");
  await advance(3000);
  await settled();
  expect(mine("did you get this")).toHaveLength(1);
});

// COI-3909: Claude Code keeps a multi-line send between pasted_content tags.
const lines = "On mobile I just got a popup.\n3 problems.\n\n1. it floats\n2. it says open";
const pasted = (text: string) => `<pasted_content id="33d7">\n${text}\n</pasted_content id="33d7">`;

it("settles a multi-line send the harness wrapped as a paste, with no warning and no tags", async () => {
  await openTranscript();
  await send(lines);
  take("p9", pasted(lines));
  await advance(3000);
  await settled();
  await advance(31_000);
  expect(screen.queryByText("Not in the transcript yet")).toBeNull();
  const row = document.querySelector('[data-row="p9"]')!;
  expect(row.textContent).toContain("3 problems.");
  expect(row.textContent, "the harness's tags are not shown").not.toContain("pasted_content");
});

it("still warns for a multi-line send the seat never takes", async () => {
  await openTranscript();
  await send(lines);
  await untilUnsent();
});

it("lets an unsent entry be dismissed", async () => {
  await openTranscript();
  await send("swallowed by a dialog");
  await untilUnsent();
  fireEvent.click(within(sendingRow()!).getByRole("button", { name: "Dismiss" }));
  await settled();
});

// COI-3690 gate: taken while the view was closed, then buried under the newest page.
const stamp = (n: number) => new Date(Date.now() + n).toISOString();
const busyWork = (from: number, count: number, last: string) => [
  ...Array.from({ length: count }, (_, n) => ({ id: `t${from + n}`, kind: "tool", at: stamp(from + n), tool: { name: "Bash", class: "shell", summary: `Ran step ${from + n}`, ok: true } })),
  { id: `r${from}`, kind: "reply", text: last, complete: true, at: stamp(from + count) },
];

/** Opens another seat in the app, so the view closes and the entry stays in memory. */
async function away(): Promise<void> {
  await bed.switchSeat(SEATS.beetle);
  await until(() => document.querySelector(".session h1")?.textContent?.includes(SEATS.beetle.name), "the other seat");
}

async function back(last: string): Promise<void> {
  await bed.switchSeat(SEATS.imp);
  if (device === "desktop") await bed.pickView("Focus");
  await transcriptHas(last);
}

it("settles a plain turn deep under the newest page", async () => {
  await openTranscript();
  await send("should be connected now");
  await away();
  bed.mock.appendTranscript(imp, [{ id: "deep1", kind: "prompt", text: "should be connected now", at: stamp(0) }, ...busyWork(100, 150, "Connected and checked.")]);
  await back("Connected and checked.");
  await settled();
  // The real entry sits above the newest page, and the read back for it may or may not
  // have drawn it yet. Either way the message shows no more than once.
  expect(mine("should be connected now").length).toBeLessThanOrEqual(1);
  expect(bed.mock.transcriptCalls.some((call) => call.session === imp && call.before !== undefined), "the view read back to find it").toBe(true);
});

it("settles a message absorbed mid-turn, between tool calls deep in the transcript", async () => {
  await openTranscript();
  await send("and pick up the other work in flight");
  await away();
  bed.mock.appendTranscript(imp, [...busyWork(300, 20, "Still on the first task."), { id: "queued1", kind: "prompt", text: "and pick up the other work in flight", at: stamp(330) }, ...busyWork(400, 120, "Picked up the rest.")]);
  await back("Picked up the rest.");
  await settled();
});

it("keeps a message the seat never took unsent after the view reads back for it", async () => {
  await openTranscript();
  await send("lost in a dialog");
  await away();
  bed.mock.appendTranscript(imp, busyWork(600, 120, "Nothing came in."));
  await back("Nothing came in.");
  await untilUnsent();
});

/** Working is recent output, so keep it coming while the seat should read busy. */
async function busy(): Promise<void> {
  pump = setInterval(() => bed.mock.push({ type: "output", session: imp, data: btoa(".") }), 300);
  await advance(1000);
  await until(working, "the seat to read as working");
}

it("reads a message sent while the seat works as queued, and settles it when taken", async () => {
  await openTranscript();
  await busy();
  await send("and pick up the rest");
  await advance(31_000);
  expect(sendingRow()!.dataset.state).toBe("queued");
  expect(sendingRow()!.textContent).toContain("Queued.");
  expect(within(sendingRow()!).queryByRole("button", { name: "Dismiss" }), "a held message asked to be dismissed").toBeNull();
  take("absorbed", "and pick up the rest");
  await advance(3000);
  await settled();
});

it("turns a queued message unsent once the seat stops without it", async () => {
  await openTranscript();
  await busy();
  await send("swallowed at the end of a turn");
  await advance(31_000);
  expect(sendingRow()!.dataset.state).toBe("queued");
  clearInterval(pump);
  await advance(14_000);
  expect(working()).toBeNull();
  expect(sendingRow()!.dataset.state).toBe("unsent");
  expect(within(sendingRow()!).getByRole("button", { name: "Dismiss" })).toBeTruthy();
});
