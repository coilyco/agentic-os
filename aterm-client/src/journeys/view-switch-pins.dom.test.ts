// COI-3647: a view switch lands on the last item, and the view follows arrivals.
// Where the feed is scrolled is layout, so what is checked is that every view shows the
// newest rows after a switch, and after the screen was up while the seat wrote more.
import { afterEach, expect, it } from "vitest";
import { SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const turn = (n: number) => [
  { id: `p${n}`, kind: "prompt", text: `Question number ${n}, with enough words to take a line or two on a phone.` },
  { id: `t${n}`, kind: "tool", tool: { name: "Bash", class: "shell", summary: `Ran step ${n}`, output: "a\nb\nc\nd\ne\nf", ok: true } },
  { id: `r${n}`, kind: "reply", text: `Answer number ${n}. It says a few things so the row has some height.`, complete: true },
];
const history = Array.from({ length: 40 }, (_, i) => turn(i + 1)).flat();
const feed = () => document.querySelector<HTMLElement>(".transcript .feed");
const shows = (words: string) => until(() => feed()?.textContent?.includes(words), `"${words}" in the feed`, 8000);

async function open(): Promise<void> {
  bed = await startBed({ device: "phone", transcript: true });
  bed.mock.setTranscript(imp, history);
  await bed.openSeat(SEATS.imp);
}

it("shows the newest row in every switch between Focus, Default and Verbose, and keeps following", async () => {
  await open();
  await bed.pickView("Focus");
  await shows("Answer number 40.");
  for (const name of ["Default", "Verbose", "Focus", "Verbose", "Default"]) {
    await bed.pickView(name);
    await shows("Answer number 40.");
  }
  expect(document.body.textContent, "a Jump to latest control").not.toMatch(/Jump to latest/);
  bed.mock.appendTranscript(imp, turn(41));
  await shows("Answer number 41.");
});

it("shows the newest rows coming back from the raw screen, and keeps following", async () => {
  await open();
  await bed.pickView("Focus");
  await bed.pickView("Verbose");
  await shows("Answer number 40.");
  await bed.pickView("Raw unwrapped");
  await until(() => !feed(), "the feed to give way to the screen");
  // The seat wrote more while its screen was up.
  bed.mock.appendTranscript(imp, [turn(41), turn(42), turn(43)].flat());
  await bed.pickView("Verbose");
  await shows("Answer number 43.");
  bed.mock.appendTranscript(imp, turn(44));
  await shows("Answer number 44.");
});
