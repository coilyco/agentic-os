// COI-3241: a worker's question relayed to the director's pane. Both rows stay marked.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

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

async function open(seat: (typeof SEATS)[keyof typeof SEATS], device: "desktop" | "phone" = "desktop") {
  bed = await startBed({ device });
  await bed.openSeat(seat);
}

it.each(["desktop", "phone"] as const)("a worker's question shows on the director's pane, naming the worker, on a %s", async (device) => {
  await open(SEATS.griffin, device);
  bed.mock.push(relayed());
  const shown = await until(card, "the card");
  expect(shown.textContent).toContain("Beetle-Ox is asking");
  fireEvent.click(within(shown).getByRole("button", { name: /Wait/ }));
  await expect.poll(() => bed.mock.answers).toEqual([{ ask_id: "relay-1", picks: [1] }]);
  await until(() => !card(), "the card to go");
});

it("the worker's own pane says where its question is, and goes there", async () => {
  await open(SEATS.beetle);
  bed.mock.push(relayed());
  await note(/question is on Griffin-Goose/);
  expect(card(), "the card shows on the director's pane, not the worker's").toBeNull();
  fireEvent.click(await screen.findByRole("button", { name: /Open Griffin-Goose/ }));
  const shown = await until(card, "the card on the director's pane");
  expect(shown.textContent).toContain("Beetle-Ox is asking");
});

it("with no director up the card shows on the worker, as an ask_choice does", async () => {
  await open(SEATS.beetle);
  bed.mock.push(relayed({ card_seat: "" }));
  await until(card, "the card");
  expect(screen.queryAllByRole("status").filter((each) => /question is on/.test(each.textContent ?? ""))).toHaveLength(0);
});

it("a repeated ask with a known id moves the card", async () => {
  await open(SEATS.beetle);
  bed.mock.push(relayed({ card_seat: "" }));
  await until(card, "the card");
  bed.mock.push(relayed());
  await until(() => !card(), "the daemon to move it to the director");
  await note(/question is on Griffin-Goose/);
});

it("both rows are marked, the worker's saying where", async () => {
  await open(SEATS.turtle);
  bed.mock.push(relayed());
  // By id: a row that names another seat in its state also matches that seat's name.
  const rowOf = (seat: { id: string }) => document.querySelector<HTMLElement>(`#tab-session-${seat.id}`);
  await until(() => rowOf(SEATS.beetle)?.textContent?.includes("asking you, on Griffin-Goose"), "the worker's row");
  await until(() => rowOf(SEATS.griffin)?.textContent?.includes("Beetle-Ox asks you"), "the director's row");
});
