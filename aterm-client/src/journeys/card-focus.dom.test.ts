// COI-3314: typing or dictating into a card's text box must not lose focus or its draft.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";
import { captured, type Scene } from "../../testbed/scenes.ts";

let bed: Bed;
const pause = (ms: number) => new Promise((done) => setTimeout(done, ms));
afterEach(() => bed.stop());

const ask = (id: string, session: string) => ({
  type: "ask",
  ask: { id, session, header: "Scope", question: `Question ${id}?`, options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: true, multi: false },
});
const OTHERS = [SEATS.beetle, SEATS.griffin, SEATS.turtle];
const output = (session: string, text: string) => bed.mock.push({ type: "output", session, data: Buffer.from(text, "utf8").toString("base64") });
const field = () => document.querySelector<HTMLInputElement>("#choice-text");

// Three other seats start and stop waiting while the seat prints, around a person typing.
async function churn(rounds: number): Promise<void> {
  for (let round = 0; round < rounds; round++) {
    OTHERS.forEach((seat, index) => bed.mock.push(ask(`other-${round}-${index}`, seat.id)));
    output(SEATS.imp.id, `\r\nstreamed line ${round}\r\n`);
    await pause(120);
    OTHERS.forEach((_, index) => bed.mock.push({ type: "asked", ask_id: `other-${round}-${index}`, state: "cancelled" }));
    await pause(120);
  }
}

// Typing as a person does: each key lands in the box and the draft follows it.
const typeInto = (box: HTMLInputElement, text: string) => {
  for (const char of text) fireEvent.input(box, { target: { value: box.value + char } });
};

async function writing(scene?: Scene) {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  if (scene) bed.mock.setScene(SEATS.imp.id, scene);
  else bed.mock.push(ask("mine", SEATS.imp.id));
  fireEvent.click(within(await until(card, "the card")).getByRole("button", { name: /Something else/ }));
  const box = await until(field, "the text box");
  await until(() => document.activeElement === box, "the text box to take focus");
  return box;
}

it("a daemon card's text box keeps focus and its draft while other seats toggle", async () => {
  const box = await writing();
  typeInto(box, "my own words");
  await churn(5);
  expect(document.activeElement, "focus left the text box").toBe(field());
  expect(field()!.value, "the draft was lost").toBe("my own words");
  typeInto(field()!, " go on");
  expect(field()!.value).toBe("my own words go on");
}, 20_000);

it("a burst of dictation lands whole while the banner churns", async () => {
  const box = await writing();
  const words = Array.from({ length: 14 }, (_, i) => `word${i}`);
  // Whole chunks inserted at once, no key events, other seats toggling.
  await Promise.all([
    churn(3),
    (async () => {
      for (const word of words) {
        fireEvent.input(field() ?? box, { target: { value: (field() ?? box).value + `${word} ` } });
        await pause(40);
      }
    })(),
  ]);
  expect(field()!.value).toBe(words.map((word) => `${word} `).join(""));
  expect(document.activeElement).toBe(field());
}, 20_000);

it("a screen-read card's text box keeps focus while the seat redraws", async () => {
  const box = await writing(captured("claude-2.1.318-72-01-q1"));
  typeInto(box, "typed in words");
  await churn(4);
  expect(document.activeElement, "focus left the text box").toBe(field());
  expect(field()!.value, "the draft was lost").toBe("typed in words");
}, 20_000);

// The dialog itself ticks, as an away-timer would: its question line changes every beat.
const ticking = (n: number): Scene => {
  const text = readFileSync(`${import.meta.dirname}/../../testbed/fixtures/captures/claude-2.1.318-72-01-q1.txt`, "utf8");
  const lines = text.replace(/\n+$/, "").split("\n").map((line) => (line.includes("Which accent color") ? `${line.trimEnd()} (continuing in ${n}s)` : line));
  return { render: (_cols, rows) => lines.slice(-rows) };
};

it("a screen-read card keeps its text box and draft when the dialog's own text ticks", async () => {
  let n = 60;
  const box = await writing(ticking(n));
  typeInto(box, "half a thought");
  for (let tick = 0; tick < 8; tick++) {
    bed.mock.setScene(SEATS.imp.id, ticking(--n));
    await pause(300);
  }
  expect(document.activeElement, "focus left the text box").toBe(field());
  expect(field()!.value, "the draft was lost").toBe("half a thought");
  typeInto(field()!, " and the rest");
  expect(field()!.value).toBe("half a thought and the rest");
}, 20_000);

it("a card that flickers away and back returns with its text box and draft", async () => {
  const box = await writing(captured("claude-2.1.318-72-01-q1"));
  typeInto(box, "kept across a redraw");
  // The dialog is off screen longer than the client waits before taking the card down.
  bed.mock.setScene(SEATS.imp.id, { render: () => ["", "Redrawing…"] });
  await until(() => !card(), "the card to come down", 10_000);
  bed.mock.setScene(SEATS.imp.id, captured("claude-2.1.318-72-01-q1"));
  await until(card, "the card to come back");
  await until(() => document.activeElement === field(), "the text box to take focus again");
  expect(field()!.value, "the draft did not come back").toBe("kept across a redraw");
}, 20_000);

it("a daemon card's text box and draft survive a seat that keeps printing for a while", async () => {
  const box = await writing();
  typeInto(box, "still here");
  // Longer than the client waits before it forgets a screen-read dialog that is gone.
  for (let beat = 0; beat < 14; beat++) {
    output(SEATS.imp.id, `\r\nstill working ${beat}\r\n`);
    await pause(500);
  }
  expect(field(), "the text box closed").not.toBeNull();
  expect(field()!.value, "the draft was lost").toBe("still here");
  expect(document.activeElement).toBe(field());
}, 20_000);
