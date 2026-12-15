// COI-5135: a Treehouse page address in a message draws a card from this device's own
// connection, in a seat's words as in yours, and a tap opens the page in place.
import { afterEach, expect, it } from "vitest";
import { fireEvent, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const PAGE = "pg_na46knbsq4tovobkcia2";
const OTHER = "pg_bbbbbbbbbbbbbbbbbbbb";
const page = (id: string, extra: Record<string, unknown> = {}) => ({ id, title: "Which lane?", origin: "treehouse", url: "", html: "<p>hi</p>", standing: true, waiting: true, store_rev: 0, ...extra });
const address = (id: string) => `${location.origin}/?page=${id}`;

async function open(reply: string): Promise<void> {
  bed = await startBed({ device: "phone", transcript: true, artifacts: true, pageStore: true });
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "p1", kind: "prompt", text: "Ask me" }]);
  bed.mock.addArtifact(SEATS.imp.id, page(PAGE));
  bed.mock.addArtifact(SEATS.imp.id, page(OTHER, { title: "Plan", waiting: false, store_rev: 3 }));
  await bed.openSeat(SEATS.imp);
  bed.mock.appendTranscript(SEATS.imp.id, [{ id: "r1", kind: "reply", text: reply, complete: true }]);
  await until(() => document.querySelectorAll(".transcript .turn").length === 2, "the reply", 8000);
}

const card = (id: string) => until(() => document.querySelector<HTMLElement>(`.transcript [data-page="${id}"]`), `the card for ${id}`);

it("hydrates a card from the seat's own page: title, seat, machine, and waiting", async () => {
  await open(`The question is at ${address(PAGE)} when you are ready.`);
  const waiting = await until(() => {
    const each = document.querySelector<HTMLElement>(`.transcript [data-page="${PAGE}"]`);
    return each?.textContent?.includes("Which lane?") ? each : null;
  }, "the hydrated card");
  expect(waiting.dataset.state).toBe("waiting");
  expect(waiting.textContent).toContain("Waiting for your answer");
  expect(waiting.textContent).toMatch(/Imp-Dragonfly \/\/ /);
});

it("says answered with the rev when the page is no longer waiting", async () => {
  await open(`Done: [the plan](${address(OTHER)})`);
  const answered = await card(OTHER);
  await until(() => answered.textContent?.includes("Plan") || null, "the title");
  expect(answered.dataset.state).toBe("answered");
  expect(answered.textContent).toContain("Answered, rev 3");
});

it("draws a card for a page this device has not read, and never claims more", async () => {
  await open(`See ${location.origin}/?page=pg_cccccccccccccccccccc&host=dmn_abcdefghij0123`);
  const unread = await card("pg_cccccccccccccccccccc");
  expect(unread.dataset.state).toBe("unread");
  expect(unread.textContent).toContain("A Treehouse page");
  expect(unread.textContent).toContain("another machine");
});

it("opens the page in place on a tap, and leaves a page in code alone", async () => {
  await open(`Here ${address(PAGE)} but not \`${address(OTHER)}\``);
  const link = await card(PAGE);
  expect(document.querySelector(`.transcript [data-page="${OTHER}"]`)).toBeNull();
  fireEvent.click(link);
  expect(await until(() => document.querySelector('[role="dialog"]'), "the reader")).not.toBeNull();
});
