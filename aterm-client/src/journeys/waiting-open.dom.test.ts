// COI-6295: a Waiting row opens its seat on the oldest ask, unfolded and focused.
// The same seat opened from the sidebar keeps the question in the notice stack.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const ask = (id: string, session: string, question: string) => ({
  type: "ask",
  ask: { id, session, header: "Merge", question, options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});
const FIRST = "Merge the retry fix into main?";
const SECOND = "Which host should the daemon log to?";
const openButton = () => screen.queryAllByRole("button", { name: /^Open the question from/ })[0];

async function toOverview(device: "desktop" | "phone"): Promise<void> {
  bed = await startBed({ device });
  await bed.load();
  fireEvent.click(await bed.host());
  await screen.findByRole("region", { name: "Seats" });
  await until(() => document.querySelector("section.overview li.row"), "the seat rows");
  bed.mock.push(ask("ask-1", SEATS.beetle.id, FIRST));
  bed.mock.push(ask("ask-2", SEATS.beetle.id, SECOND));
  bed.mock.push(ask("ask-3", SEATS.turtle.id, "Restart the daemon now?"));
  await until(() => document.querySelector('section[data-group="needs"] li[data-seat]'), "the Waiting group");
}

it.each(["desktop", "phone"] as const)("a Waiting row opens its seat on the oldest ask, unfolded and focused, on a %s", async (device) => {
  await toOverview(device);
  const row = await until(() => document.querySelector<HTMLButtonElement>(`section[data-group="needs"] li[data-seat="${SEATS.beetle.id}"] button.open`), "Beetle-Ox's Waiting row");
  expect(row.textContent, "the row quotes the oldest ask").toContain(FIRST);
  fireEvent.click(row);
  const open = await until(() => card(), "the ask card, with no Open button to press first");
  expect(open.textContent).toContain(FIRST);
  expect(open.textContent, "the newer ask is behind it").not.toContain(SECOND);
  await until(() => open.contains(document.activeElement), "focus inside the card");
}, 30_000);

it.each(["desktop", "phone"] as const)("the same seat opened from the seat list keeps its question unopened, on a %s", async (device) => {
  await toOverview(device);
  // Another seat first, so the list is on screen (a phone keeps it behind a button).
  fireEvent.click(await until(() => document.querySelector<HTMLButtonElement>(`li[data-seat="${SEATS.imp.id}"] button.open`), "Imp-Dragonfly's row"));
  await until(() => document.querySelector(".xterm"), "the other seat's terminal");
  await bed.switchSeat(SEATS.beetle);
  await until(() => openButton(), "the Open button on the notice");
  expect(card(), "the question is not unfolded").toBeNull();
}, 30_000);
