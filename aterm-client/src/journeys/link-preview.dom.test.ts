// COI-4809: a web address you sent gets a card from the daemon's `link_preview`
// (references/link-preview.md). A seat's address waits for a tap (COI-5135).
import { afterEach, expect, it, vi } from "vitest";
import type { MockPreviews } from "../testing/mock-daemon.ts";
import { fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const PAGE = "https://pages.example/post";
const EMPTY = "https://pages.example/empty";
const answers: MockPreviews = { [PAGE]: { state: "ok", title: "A page about vines", description: "How they climb.", site: "Pages", image: { type: "image/png", data: "iVBORw0KGgo=" } } };

async function open(previews: MockPreviews | undefined, prompt: string, reply = "Done."): Promise<void> {
  bed = await startBed({ device: "phone", transcript: true, previews });
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "p1", kind: "prompt", text: prompt }]);
  await bed.openSeat(SEATS.imp);
  bed.mock.appendTranscript(SEATS.imp.id, [{ id: "r1", kind: "reply", text: reply, complete: true }]);
  await until(() => document.querySelectorAll(".transcript .turn").length === 2, "the reply", 8000);
}

const cards = () => [...document.querySelectorAll<HTMLElement>(".transcript .previews li")];
const settled = () => new Promise((done) => setTimeout(done, 100));

it("draws a card under your message, with the real host, and opens it on a tap", async () => {
  const seen: string[] = [];
  vi.spyOn(window, "open").mockImplementation((url) => (seen.push(String(url)), null));
  await open(answers, `Read ${PAGE}`);
  const card = await until(() => cards()[0], "the card");
  expect(card.textContent).toContain("A page about vines");
  expect(card.textContent).toContain("Pages // pages.example");
  expect(card.querySelector("img")!.getAttribute("src")).toMatch(/^data:image\/png;base64,/);
  fireEvent.click(within(card).getByRole("link"));
  expect(seen).toEqual([PAGE]);
});

it("holds an address a seat wrote until a tap, then asks about that one and draws its card", async () => {
  await open(answers, "Go on", `Look at ${PAGE}?secret=1 and ${EMPTY}`);
  const held = await until(() => document.querySelectorAll<HTMLElement>("[data-held]"), "the held cards");
  expect([...held].map((each) => each.dataset.held)).toEqual([`${PAGE}?secret=1`, EMPTY]);
  await settled();
  expect(bed.mock.previewCalls, "no tap, no fetch").toEqual([]);
  fireEvent.click(held[1]!);
  await until(() => bed.mock.previewCalls.length === 1, "the one question");
  expect(bed.mock.previewCalls).toEqual([EMPTY]);
  expect(await until(() => within(document.body).queryByText(/No preview for pages\.example/), "the empty note")).not.toBeNull();
  expect(document.querySelectorAll("[data-held]"), "the other address is still held").toHaveLength(1);
});

it("draws nothing for a page with nothing to show", async () => {
  await open(answers, `Read ${EMPTY}`);
  await until(() => bed.mock.previewCalls.length === 1, "the question");
  await settled();
  expect(cards()).toHaveLength(0);
});

it("asks nothing of a host that cannot read pages", async () => {
  await open(undefined, `Read ${PAGE}`);
  await settled();
  expect(bed.mock.previewCalls).toEqual([]);
});
