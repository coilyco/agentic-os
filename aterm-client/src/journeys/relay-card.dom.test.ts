// a worker's question relayed through the director. COI-4420: it is answered on
// the worker's own seat, and the director's pane has the button that goes there.
import { afterEach, expect, it } from "vitest";
import { card, composer, fireEvent, openCard, pressSend, screen, SEATS, sentTo, startBed, type Bed, typeInto, until, within } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const relayed = (over: Record<string, unknown> = {}) => ({
  type: "ask",
  ask: {
    id: "relay-1",
    session: SEATS.beetle.id,
    from: "eng-platform Beetle-Ox",
    header: "Scope",
    question: "Ship the migration tonight, or wait for review?",
    options: [
      { label: "Tonight", description: "Faster, no second look." },
      { label: "Wait", description: "Safer, a day later." },
    ],
    allow_other: false,
    multi: false,
    relay: true,
    card_seat: SEATS.griffin.id,
    ...over,
  },
});
const note = (text: RegExp) => until(() => screen.queryAllByRole("status").find((each) => text.test(each.textContent ?? "")), `a status reading ${text}`);
const notes = (text: RegExp) => screen.queryAllByRole("status").filter((each) => text.test(each.textContent ?? ""));
const goButton = (name: string) => screen.queryByRole("button", { name: `Go to ${name}` });
// By id: a row that names another seat in its state also matches that seat's name.
const rowOf = (seat: { id: string }) => document.querySelector<HTMLElement>(`#tab-session-${seat.id}`);

async function open(seat: (typeof SEATS)[keyof typeof SEATS], device: "desktop" | "phone" = "desktop") {
  bed = await startBed({ device });
  await bed.openSeat(seat);
}

it.each(["desktop", "phone"] as const)("on a %s, the director's pane goes to the asking seat in one tap, and the answer is given there", async (device) => {
  await open(SEATS.griffin, device);
  bed.mock.push(relayed());
  await note(/Beetle-Ox asks you.*Ship the migration/);
  expect(card(), "the director does not re-ask the question").toBeNull();
  fireEvent.click(goButton("Beetle-Ox")!);
  const shown = await openCard();
  expect(shown.textContent).toContain("Beetle-Ox is asking");
  expect(goButton("Beetle-Ox"), "the asking seat has no button to itself").toBeNull();
  await expect.poll(() => shown.contains(document.activeElement), { message: "the card takes the keyboard" }).toBe(true);
  fireEvent.click(within(shown).getByRole("button", { name: /Wait/ }));
  await expect.poll(() => bed.mock.answers).toEqual([{ ask_id: "relay-1", picks: [1] }]);
  await until(() => !card(), "the card to go");
});

// a seat's name showed up in its input box, and these taps were the suspects.
it.each(["desktop", "phone"] as const)("on a %s, switching seats and going to one writes nothing into any input box", async (device) => {
  await open(SEATS.griffin, device);
  bed.mock.push(relayed());
  await note(/Beetle-Ox asks you/);
  fireEvent.click(goButton("Beetle-Ox")!);
  await openCard();
  await bed.switchSeat(SEATS.turtle);
  await bed.switchSeat(SEATS.griffin);
  await bed.switchSeat(SEATS.beetle);
  await expect.poll(() => bed.mock.idleMs()).toBeGreaterThan(300);
  for (const seat of Object.values(SEATS)) expect(sentTo(bed, seat), `typed into ${seat.name}`).toBe("");
  expect(bed.mock.composes).toEqual([]);
});

it("the director's composer still sends while a worker's question waits", async () => {
  await open(SEATS.griffin);
  bed.mock.push(relayed());
  await note(/Beetle-Ox asks you/);
  typeInto(composer(), "carry on");
  await pressSend();
  await expect.poll(() => sentTo(bed, SEATS.griffin)).toContain("carry on");
});

it("the button goes once the question is settled", async () => {
  await open(SEATS.griffin);
  bed.mock.push(relayed());
  await note(/Beetle-Ox asks you/);
  bed.mock.push({ type: "asked", ask_id: "relay-1", state: "answered" });
  await until(() => !goButton("Beetle-Ox"), "the button to go");
});

it("two workers waiting get a button each, beside the director's own question", async () => {
  await open(SEATS.griffin);
  bed.mock.push(relayed());
  bed.mock.push(relayed({ id: "relay-2", session: SEATS.turtle.id, from: "sysadmin Turtle-Ox", question: "Restart now?" }));
  bed.mock.push(relayed({ id: "own-1", session: SEATS.griffin.id, from: "prod-director Griffin-Goose", question: "Open a platform seat?", relay: false, card_seat: "" }));
  await note(/Turtle-Ox asks you/);
  expect(goButton("Beetle-Ox")).not.toBeNull();
  expect(goButton("Turtle-Ox")).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: new RegExp(`^Open the question from ${SEATS.griffin.name}`) }));
  expect((await until(card, "the director's own card")).textContent).toContain("Open a platform seat?");
});

it("on a phone, a card folded earlier opens unfolded from the button", async () => {
  await open(SEATS.beetle, "phone");
  bed.mock.push(relayed());
  fireEvent.click(within(await openCard()).getByRole("button", { name: "Minimize" }));
  await bed.switchSeat(SEATS.griffin);
  fireEvent.click(await screen.findByRole("button", { name: "Go to Beetle-Ox" }));
  const shown = await openCard();
  expect(within(shown).queryByRole("button", { name: /Wait/ })).not.toBeNull();
});

it("with no director up the card shows on the worker alone, as an ask_choice does", async () => {
  await open(SEATS.beetle);
  bed.mock.push(relayed({ card_seat: "" }));
  await openCard();
  expect(notes(/asks you/)).toHaveLength(0);
});

it("a repeated ask with a new director moves the button and keeps the card on the worker", async () => {
  await open(SEATS.griffin);
  bed.mock.push(relayed({ card_seat: "" }));
  bed.mock.push(relayed());
  await note(/Beetle-Ox asks you/);
  bed.mock.push(relayed({ card_seat: SEATS.imp.id }));
  await until(() => !goButton("Beetle-Ox"), "the button to leave the first director");
  await bed.switchSeat(SEATS.imp);
  await note(/Beetle-Ox asks you/);
});

it("both rows are marked, and only the asking seat is counted as needing the person", async () => {
  await open(SEATS.turtle);
  bed.mock.push(relayed());
  await until(() => rowOf(SEATS.beetle)?.getAttribute("aria-label")?.includes("asking you"), "the worker's row");
  await until(() => rowOf(SEATS.griffin)?.textContent?.includes("Beetle-Ox asks you"), "the director's row");
  expect(rowOf(SEATS.beetle)!.querySelector(".ask-badge"), "the asking seat's creature").not.toBeNull();
  await until(() => document.title.startsWith("(1)"), "one seat in the title count");
});
