// COI-3532: Focus, Default and Verbose views of a seat, read from its transcript.
// Peer messages never show in them. Two of the five choices show the raw screen.
// Where the menu hangs, 44px targets and scroll position are layout, so not here.
import { existsSync, readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, openSideTab, pause, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const OUTPUT = Array.from({ length: 8 }, (_, i) => `gate line ${i + 1}`).join("\n");
const transcript = [
  { id: "p1", kind: "prompt", text: "Why does the wrapped row hide the stripe?", at: "2026-11-10T21:00:00Z" },
  { id: "r1", kind: "reply", text: "I will read the component first.", at: "2026-11-10T21:00:02Z" },
  { id: "t1", kind: "tool", tool: { name: "Read", class: "read", summary: "Read Terminal.svelte", output: "654 lines", ok: true } },
  { id: "t2", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran just aterm-client-gate", output: OUTPUT, ok: false } },
  { id: "r2", kind: "reply", text: "The stripe was placed by row number, which a folded row breaks.", complete: true, model: "claude-opus" },
  { id: "x1", kind: "peer", text: "[from eng-platform Beetle-Ox] Is the frame fixed?", from: { role: "eng-platform", identity: "Beetle-Ox" } },
  { id: "x3", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran git log" }, for: "x1" },
  { id: "x2", kind: "reply", text: "Yes, the frame is fixed.", complete: true, for: "x1" },
  { id: "p2", kind: "prompt", text: "Thanks, carry on." },
  { id: "r3", kind: "reply", text: "Carrying on.", complete: true },
];

const view = () => document.querySelector<HTMLElement>(".transcript");
const says = (words: string, timeout = 5000) => until(() => view()?.textContent?.includes(words), `"${words}" in the view`, timeout);
const absent = (words: string) => expect(view()!.textContent, `"${words}" in the view`).not.toContain(words);

async function open(device: Device = "phone", options: Parameters<typeof startBed>[0] = {}): Promise<void> {
  bed = await startBed({ device, transcript: true, ...options });
  bed.mock.setTranscript(imp, transcript);
  await bed.openSeat(SEATS.imp);
}

/** The View button's name, read from the sidebar and put away again, once it settles. */
async function viewIs(name: string | RegExp): Promise<void> {
  const want = typeof name === "string" ? new RegExp(`^${name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`) : name;
  let label = "";
  for (let tries = 0; tries < 12; tries++) {
    const panel = await bed.seatMenu();
    const button = await until(() => within(panel).queryByRole("button", { name: /^View: / }), "the View button");
    label = button.getAttribute("aria-label") ?? "";
    await bed.closeSidebar();
    if (want.test(label)) return;
    await pause(250);
  }
  expect(label).toMatch(want);
}

it("shows all five views in one dropdown, says why the levels are off with no transcript, and Escape goes back", async () => {
  bed = await startBed({ device: "phone", feedback: true, version: "aos-v0.578.0" });
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  expect(within(panel).getByRole("button", { name: "Send feedback" }), "Send feedback beside it").toBeTruthy();
  const button = await until(() => within(panel).queryByRole("button", { name: /^View: / }), "the View button");
  expect(button.textContent?.replace(/\s+/g, " ").trim(), "names the section and the view").toBe("View Raw unwrapped");
  fireEvent.click(button);
  const picker = await until(() => screen.queryByRole("menu", { name: "View" }), "the picker");
  const radios = within(picker).getAllByRole("menuitemradio");
  expect(radios).toHaveLength(5);
  for (const [i, name] of ["Focus", "Default", "Verbose", "Raw wrapped", "Raw unwrapped"].entries()) expect(radios[i]!.textContent).toContain(name);
  // No transcript here: one line says why, and the raw views remain (COI-4039).
  expect(within(picker).getAllByText("This host sends no transcript, so only its screen shows.")).toHaveLength(1);
  for (const i of [0, 1, 2]) expect((radios[i] as HTMLButtonElement).disabled).toBe(true);
  expect(document.activeElement, "the view on screen has the focus").toBe(radios[4]);
  fireEvent.keyDown(picker, { key: "ArrowDown" });
  expect(document.activeElement, "arrows skip the levels it cannot show").toBe(radios[3]);
  fireEvent.keyDown(picker, { key: "Escape" });
  await until(() => !screen.queryByRole("menu", { name: "View" }), "Escape to put the picker away");
  expect(button.getAttribute("aria-label"), "Escape keeps the view").toBe("View: Raw unwrapped. Change the view");
  expect(document.activeElement, "and focus goes back to the button").toBe(button);
});

it("opens a seat whose transcript cannot be read on its screen, and says why in one line", async () => {
  bed = await startBed({ device: "phone", transcript: true });
  bed.mock.refuseTranscript(imp, "unreadable_format");
  await bed.openSeat(SEATS.imp);
  await until(() => document.querySelector(".fallback")?.textContent === "This seat's transcript is in a format Treehouse does not read yet. Showing the screen.", "the fallback line");
  expect(view(), "a transcript view").toBeNull();
  expect(document.querySelector(".xterm"), "the raw screen").toBeTruthy();
  await viewIs(/^View: Raw/);
});

it("opens on Focus with each turn's last reply, a line per tool, and another seat's message", async () => {
  await open();
  await until(view, "the view");
  await says("The stripe was placed by row number");
  await viewIs("View: Focus. Change the view");
  for (const words of ["Why does the wrapped row hide the stripe?", "Ran just aterm-client-gate"]) expect(view()!.textContent).toContain(words);
  absent("I will read the component first.");
  absent("gate line 1");
  // COI-4091: another seat's message is part of the view, named, without its stamp.
  const peer = view()!.querySelector<HTMLElement>(".from-seat")!;
  expect(peer.textContent).toContain("Is the frame fixed?");
  // COI-4168: the header reads sender to this seat, a creature at each end.
  expect(peer.querySelector(".by")!.textContent!.replace(/\s+/g, " ")).toContain("Beetle-Ox to Imp-Dragonfly");
  expect(peer.querySelectorAll("img.creature")).toHaveLength(2);
  expect(view()!.querySelector(".turn:not(.from-seat):not(.me) img.creature"), "a reply's creature").toBeTruthy();
  absent("[from eng-platform");
  for (const words of ["Yes, the frame is fixed.", "Ran git log", "Carrying on."]) expect(view()!.textContent).toContain(words);
  await until(() => view()!.getAttribute("data-phase") === "ready", "a current transcript");
  expect(view()!.querySelector(".source"), "a current transcript says something").toBeNull();
});

it("adds every reply and three lines of a result in Default, and all of it in Verbose", async () => {
  await open();
  await says("The stripe");
  await bed.pickView("Default");
  await says("I will read the component first.");
  expect(view()!.textContent).toContain("gate line 3");
  absent("gate line 4");
  expect(view()!.textContent).toContain("5 more lines. Verbose shows them.");
  expect(view()!.textContent, "another seat's message").toContain("Is the frame fixed");
  await bed.pickView("Verbose");
  await says("gate line 8");
  absent("more lines");
  expect(view()!.textContent, "a failed step says so").toContain("failed");
  await bed.pickView("Raw unwrapped");
  await viewIs("View: Raw unwrapped. Change the view");
  expect(view()).toBeNull();
  expect(document.querySelector(".xterm")).toBeTruthy();
  await bed.pickView("Verbose");
  await until(view, "the view again");
});

it("keeps the stop as the seat's own, on the device", async () => {
  await open();
  await says("The stripe");
  await bed.pickView("Default");
  await bed.reopenSeat(SEATS.imp);
  await until(() => screen.queryByRole("heading", { name: SEATS.imp.name, level: 1 }), "the seat");
  await viewIs("View: Default. Change the view");
  await bed.switchSeat(SEATS.beetle);
  // That seat has nothing for Focus, so on Auto it opens on its screen (COI-4091).
  await viewIs(/^View: Raw/);
});

it("takes Raw wrapped and Raw unwrapped at once, and folds the screen as the switch does", async () => {
  await open();
  await says("The stripe");
  await bed.pickView("Raw wrapped");
  await viewIs("View: Raw wrapped. Change the view");
  expect(view()).toBeNull();
  await until(() => document.querySelector(".term-host")?.classList.contains("wrapping"), "the screen to fold its lines");
  await bed.pickView("Raw unwrapped");
  await viewIs("View: Raw unwrapped. Change the view");
  expect(document.querySelector(".term-host")!.classList.contains("wrapping")).toBe(false);
});

it("reads a view stored by the old row and the wrap switch as the same choice", async () => {
  bed = await startBed({ device: "phone", transcript: true });
  // The row kept {level, raw}, and the toolbar switch kept a list of wrapped seats.
  localStorage.setItem("aterm.seat-view.v1", JSON.stringify([[imp, { level: "verbose", raw: true }]]));
  localStorage.setItem("aterm.terminal-wrap.v1", JSON.stringify([imp]));
  bed.mock.setTranscript(imp, transcript);
  await bed.openSeat(SEATS.imp);
  await viewIs("View: Raw wrapped. Change the view");
  await bed.switchSeat(SEATS.beetle);
  await viewIs(/^View: Raw/);
});

it("brings a line the seat writes later on its own, asked for by the cursor", async () => {
  await open();
  await says("Carrying on.");
  bed.mock.appendTranscript(imp, [{ id: "r4", kind: "reply", text: "A line written a moment later.", complete: true }]);
  await says("A line written a moment later.", 8000);
  expect(bed.mock.transcriptCalls.some((call) => call.since !== undefined), "it asked since a cursor").toBe(true);
});

it("reads an item the host calls shared as an ordinary reply under the message", async () => {
  bed = await startBed({ device: "phone", transcript: true });
  bed.mock.setTranscript(imp, [
    { id: "p1", kind: "prompt", text: "Refactor it." },
    { id: "x1", kind: "peer", text: "ping", from: { role: "eng-platform", identity: "Beetle-Ox" } },
    { id: "r1", kind: "reply", text: "Refactor done.", complete: true, for: "x1", shared: true },
  ]);
  await bed.openSeat(SEATS.imp);
  await says("Refactor done.");
  expect(view()!.querySelector(".from-seat")!.textContent).toContain("ping");
  absent("May answer");
});

// COI-4142: the top reads the page before itself. Show earlier stays for a keyboard.
it("reads the page before the first one when the top is reached", async () => {
  bed = await startBed({ device: "phone", transcript: true });
  const long = Array.from({ length: 120 }, (_, index) => ({ id: `n${index}`, kind: index % 2 === 0 ? "prompt" : "reply", text: `message ${index}` }));
  bed.mock.setTranscript(imp, long);
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Default");
  await says("message 119");
  // With no layout the feed sits at its top, so the page before is read at once.
  await says("message 20", 8000);
  expect(bed.mock.transcriptCalls.some((call) => call.before !== undefined), "it asked for the page before").toBe(true);
});

it("shows a peer message in the Messages panel and in the view", async () => {
  await open();
  await says("The stripe");
  bed.mock.push({ type: "message", message: { id: "m1", from: "eng-platform Beetle-Ox", target: "frontend-eng", session: imp, state: "delivered", text: "Is the frame fixed?" } });
  await openSideTab(bed, "Messages");
  await until(() => screen.queryAllByText("Is the frame fixed?").length > 0, "the message in the panel");
  expect(view()!.textContent).toContain("Is the frame fixed");
});

it("keeps a desktop's screen named Raw unwrapped, with Focus one pick away", async () => {
  await open("desktop");
  await viewIs("View: Raw unwrapped. Change the view");
  expect(view()).toBeNull();
  expect(document.querySelector(".xterm")).toBeTruthy();
  await bed.pickView("Focus");
  await says("The stripe was placed by row number");
});

// The daemon's own replies for its three fixtures, replayed as it would send them.
const golden = process.env.ATERM_TRANSCRIPT_GOLDEN ?? `${import.meta.dirname}/../../../aterm/testdata/transcript/`;

for (const reader of ["claude", "codex", "opencode"]) {
  it.skipIf(!existsSync(`${golden}claude.golden.json`))(`${reader}: reads as prompts, replies, tool lines and other seats' messages`, async () => {
    const reply = JSON.parse(readFileSync(`${golden}${reader}.golden.json`, "utf8")) as { items: { kind: string; text?: string; tool?: { summary: string; ok?: boolean } }[] };
    bed = await startBed({ device: "phone", transcript: true });
    bed.mock.setTranscript(imp, reply.items);
    await bed.openSeat(SEATS.imp);
    await says(reply.items.find((item) => item.kind === "prompt")!.text!);
    await bed.pickView("Verbose");
    const failed = reply.items.find((item) => item.tool?.ok === false)!;
    await says(failed.tool!.summary);
    expect(view()!.textContent).toContain("failed");
    expect(view()!.querySelectorAll(".from-seat").length, "another seat's message is drawn").toBeGreaterThan(0);
  });
}
