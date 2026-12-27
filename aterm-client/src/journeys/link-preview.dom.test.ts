// a web address you sent gets a card from the daemon's `link_preview`
// (references/link-preview.md). A seat's address previews with no tap.
import { afterEach, expect, it, vi } from "vitest";
import type { MockPreviews } from "../testing/mock-daemon.ts";
import { fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const PAGE = "https://pages.example/post";
const EMPTY = "https://pages.example/empty";
const STOCK = "https://claude.ai/artifact/00000000";
const answers: MockPreviews = { [STOCK]: { state: "ok", title: "Claude Artifact", description: "Try out Artifacts created by Claude users" }, [PAGE]: { state: "ok", title: "A page about vines", description: "How they climb.", site: "Pages", image: { type: "image/png", data: "iVBORw0KGgo=" } } };

async function open(previews: MockPreviews | undefined, prompt: string, reply = "Done.", device: "desktop" | "phone" = "phone"): Promise<void> {
  bed = await startBed({ device, transcript: true, previews });
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "p1", kind: "prompt", text: prompt }]);
  await bed.openSeat(SEATS.imp);
  // Desktop opens on Focus, which shows only the newest turn.
  if (device === "desktop") await bed.pickView("Default");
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
  expect(card.textContent).toContain("pages.example");
  expect(card.querySelector("img")!.getAttribute("src")).toMatch(/^data:image\/png;base64,/);
  fireEvent.click(within(card).getByRole("link"));
  expect(seen).toEqual([PAGE]);
});

it("keeps a phone's card to the title, the real host and a small picture", async () => {
  await open(answers, `Read ${PAGE}`);
  const card = await until(() => cards()[0], "the card");
  expect(card.querySelector<HTMLElement>("a")!.dataset.compact).toBe("true");
  expect(card.textContent).toContain("A page about vines");
  expect(card.textContent).toContain("pages.example");
  expect(card.textContent, "the site's own name goes with its description").not.toContain("Pages //");
  expect(card.textContent).not.toContain("How they climb.");
  expect(card.querySelector("img")).not.toBeNull();
});

it("keeps the description and site name on a desktop card", async () => {
  await open(answers, `Read ${PAGE}`, "Done.", "desktop");
  const card = await until(() => cards()[0], "the card");
  expect(card.querySelector<HTMLElement>("a")!.dataset.compact).toBe("false");
  expect(card.textContent).toContain("Pages // pages.example");
  expect(card.textContent).toContain("How they climb.");
});

it("draws a card for an address a seat wrote, with no tap", async () => {
  await open(answers, "Go on", `Look at ${PAGE} and ${EMPTY}`);
  const card = await until(() => cards()[0], "the seat's card");
  expect(card.textContent).toContain("A page about vines");
  expect(document.querySelectorAll("[data-held], button.card"), "nothing waits for a tap").toHaveLength(0);
  await until(() => bed.mock.previewCalls.length === 2, "both questions");
  expect(bed.mock.previewCalls.sort()).toEqual([EMPTY, PAGE]);
  expect(cards(), "the empty page leaves no hole").toHaveLength(1);
});

it("draws nothing for a page with nothing to show", async () => {
  await open(answers, `Read ${EMPTY}`);
  await until(() => bed.mock.previewCalls.length === 1, "the question");
  await settled();
  expect(cards()).toHaveLength(0);
});

it("draws no card for a site's stock card, and keeps the link", async () => {
  await open(answers, "Go on", `Board: ${STOCK} and ${PAGE}`, "desktop");
  await until(() => cards().length === 1 && bed.mock.previewCalls.length === 2, "the other card");
  await settled();
  expect(cards().map((card) => card.querySelector("a")!.getAttribute("href"))).toEqual([PAGE]);
  expect(document.querySelector(`.transcript a[href="${STOCK}"]`)).not.toBeNull();
});

it("asks nothing of a host that cannot read pages", async () => {
  await open(undefined, `Read ${PAGE}`);
  await settled();
  expect(bed.mock.previewCalls).toEqual([]);
});
