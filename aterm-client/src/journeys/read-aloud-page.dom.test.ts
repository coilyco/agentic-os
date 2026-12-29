// COI-6398: a page's Read aloud starts only from a click. Without the ElevenLabs route it
// reads in the device's voice and says so, and Stop ends it.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
// jsdom plays no audio, and says so loudly when asked to.
beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockReturnValue(undefined);
});
afterEach(async () => {
  await bed.stop();
  // Only these two, since the bed stubs globals of its own that must stay.
  for (const name of ["speechSynthesis", "SpeechSynthesisUtterance"]) Reflect.deleteProperty(window, name);
  vi.restoreAllMocks();
});

const PAGE = `pg_${"b".repeat(20)}`;
const page = { id: PAGE, origin: "treehouse", title: "Launch notes", url: "", html: "<h1>Plan</h1><p>Ship on Friday. <script>x()</script>Then rest.</p>", standing: true, waiting: false };

function deviceVoice() {
  const said: string[] = [];
  const synth = { speak: vi.fn((utterance: { text: string; onend?: () => void }) => void said.push(utterance.text)), cancel: vi.fn(), pause: vi.fn(), resume: vi.fn() };
  Object.defineProperty(window, "speechSynthesis", { configurable: true, value: synth });
  Object.defineProperty(window, "SpeechSynthesisUtterance", { configurable: true, value: class { onend: (() => void) | null = null; onerror: unknown = null; constructor(public text: string) {} } });
  return { said, synth };
}

async function reader(): Promise<HTMLElement> {
  bed = await startBed({ artifacts: true });
  bed.mock.addArtifact(SEATS.imp.id, page);
  await bed.load();
  fireEvent.click(await bed.host());
  const { app, openPage } = await import("../lib/app.svelte");
  await until(() => app.artifacts[PAGE], "the page to arrive");
  openPage(PAGE);
  return until(() => screen.queryByRole("dialog", { name: "Launch notes" }), "the reader");
}

it("reads nothing until Read aloud is clicked, then reads the page's words in the device voice and says so", async () => {
  const voice = deviceVoice();
  const open = await reader();
  await new Promise((done) => setTimeout(done, 100));
  expect(voice.synth.speak, "nothing at rest").not.toHaveBeenCalled();

  fireEvent.click(within(open).getByRole("button", { name: "Read this page aloud" }));
  await until(() => voice.said.length > 0, "the device voice to speak");
  const words = voice.said.join(" ");
  expect(words).toContain("Launch notes.");
  expect(words).toContain("Ship on Friday.");
  expect(words, "script text is not read").not.toContain("x()");
  await until(() => within(open).queryByText(/Reading in this device's voice/), "the visible note");
  expect(within(open).getByText(/ElevenLabs is not available here\./)).toBeTruthy();

  fireEvent.click(within(open).getByRole("button", { name: "Stop reading" }));
  await until(() => within(open).queryByRole("button", { name: "Read this page aloud" }), "the button to return");
  expect(voice.synth.cancel).toHaveBeenCalled();
}, 30_000);

it("says so when this device has no voice at all", async () => {
  const open = await reader();
  fireEvent.click(within(open).getByRole("button", { name: "Read this page aloud" }));
  await until(() => within(open).queryByText(/no voice to read with/), "the note");
}, 30_000);

it("reads a seat's whole reply from its sheet only on a click, and ends the read when the sheet closes", async () => {
  const voice = deviceVoice();
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  bed.mock.setLastReply(SEATS.imp.id, { text: "First line.\n\nSecond **bold** line with `code`.", ageSeconds: 30 });
  fireEvent.click(await until(() => screen.queryByRole("button", { name: /Last reply from Imp-Dragonfly/ }), "the pin"));
  const sheet = await until(() => screen.queryByRole("dialog", { name: /Last reply from Imp-Dragonfly/ }), "the sheet");
  await until(() => within(sheet).queryByRole("button", { name: "Read this reply aloud" }), "the button, once the whole reply is here");
  expect(voice.synth.speak, "nothing at rest").not.toHaveBeenCalled();

  fireEvent.click(within(sheet).getByRole("button", { name: "Read this reply aloud" }));
  await until(() => voice.said.length > 0, "the device voice to speak");
  expect(voice.said.join(" ")).toContain("Second bold line with code.");
  fireEvent.keyDown(sheet, { key: "Escape" });
  await until(() => voice.synth.cancel.mock.calls.length > 1, "the read to end with the sheet");
}, 30_000);
