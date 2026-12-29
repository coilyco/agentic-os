// COI-6294: on a phone, one control with the count of seats waiting on Kai sits on the
// overview and inside a seat. It opens the list, a row opens its seat, and zero hides it.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const ask = (id: string, session: string, question: string) => ({
  type: "ask",
  ask: { id, session, header: "Merge", question, options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
});
const control = () => document.querySelector<HTMLButtonElement>("button.needs");
const count = () => control()?.querySelector(".count")?.textContent;
const list = () => screen.queryByRole("dialog", { name: "Waiting on you" });
const ASKS = { beetle: "Merge the retry fix into main?", turtle: "Restart the daemon now?" };

async function toOverview(): Promise<void> {
  bed = await startBed({ device: "phone" });
  await bed.load();
  fireEvent.click(await bed.host());
  await screen.findByRole("region", { name: "Seats" });
  await until(() => document.querySelector("section.overview li.row"), "the seat rows");
}

it("is absent with no one waiting, counts the seats that wait, and goes again at zero", async () => {
  await toOverview();
  expect(control(), "nothing waits").toBeNull();
  bed.mock.push(ask("ask-1", SEATS.beetle.id, ASKS.beetle));
  bed.mock.push(ask("ask-2", SEATS.turtle.id, ASKS.turtle));
  await until(() => count() === "2", "the control to say 2");
  expect(control()!.getAttribute("aria-label")).toContain("2 seats are waiting on you");
  bed.mock.push({ type: "asked", ask_id: "ask-1", state: "answered", picks: [0] });
  await until(() => count() === "1", "the control to say 1");
  bed.mock.push({ type: "asked", ask_id: "ask-2", state: "cancelled" });
  await until(() => control() === null, "the control to go at zero");
}, 30_000);

it("opens a list of the waiting seats with their ask titles, and a row opens that seat on its ask", async () => {
  await toOverview();
  bed.mock.push(ask("ask-1", SEATS.beetle.id, ASKS.beetle));
  bed.mock.push(ask("ask-2", SEATS.turtle.id, ASKS.turtle));
  await until(() => count() === "2", "the control to say 2");
  fireEvent.click(control()!);
  const open = await until(list, "the list");
  const rows = within(open).getAllByRole("button").filter((each) => each.classList.contains("row"));
  expect(rows).toHaveLength(2);
  expect(rows.map((each) => each.textContent).join(" ")).toContain(ASKS.beetle);
  expect(rows.map((each) => each.textContent).join(" ")).toContain(ASKS.turtle);
  fireEvent.click(rows.find((each) => each.textContent?.includes("Turtle-Ox"))!);
  const shown = await until(() => card(), "Turtle-Ox's ask card");
  expect(shown.textContent).toContain(ASKS.turtle);
  expect(list(), "the list closes").toBeNull();
}, 30_000);

it("shows inside a seat, with the same count, and a row there opens the other seat", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  expect(control(), "nothing waits").toBeNull();
  bed.mock.push(ask("ask-1", SEATS.beetle.id, ASKS.beetle));
  bed.mock.push(ask("ask-2", SEATS.turtle.id, ASKS.turtle));
  await until(() => count() === "2", "the control to say 2 inside a seat");
  fireEvent.click(control()!);
  const rows = within(await until(list, "the list")).getAllByRole("button").filter((each) => each.classList.contains("row"));
  fireEvent.click(rows.find((each) => each.textContent?.includes("Beetle-Ox"))!);
  const shown = await until(() => card(), "Beetle-Ox's ask card");
  expect(shown.textContent).toContain(ASKS.beetle);
}, 30_000);
