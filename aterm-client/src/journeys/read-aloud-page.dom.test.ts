// COI-6398: Read aloud starts only from a click, in the device's voice when the
// ElevenLabs route is missing, and says so. COI-6462: a reply has it, a page does not.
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

it("a page in the reader carries no Read aloud and no note about where its answers are kept (COI-6462)", async () => {
  const open = await reader();
  await new Promise((done) => setTimeout(done, 100));
  expect(within(open).queryByRole("button", { name: /aloud/i })).toBeNull();
  expect(open.textContent).not.toContain("kept on its machine");
});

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
