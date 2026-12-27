// COI-4142: scrolling up a long transcript reads back to the first turn, and Jump to
// latest returns. jsdom lays out no heights, so the feed's box is stubbed: 60px a row in
// an 800px view, and a scrollTop that holds its value. Browser anchoring is untested.
import { afterEach, beforeEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
const top = new WeakMap<Element, number>();
const isFeed = (el: Element) => el.classList.contains("feed");
const ROW_PX = 60;
const VIEW_PX = 800;

beforeEach(() => {
  const proto = HTMLElement.prototype;
  Object.defineProperty(proto, "scrollHeight", { configurable: true, get() { return isFeed(this) ? this.children.length * ROW_PX : 0; } });
  Object.defineProperty(proto, "clientHeight", { configurable: true, get() { return isFeed(this) ? VIEW_PX : 0; } });
  Object.defineProperty(proto, "scrollTop", { configurable: true, get() { return top.get(this) ?? 0; }, set(value: number) { top.set(this, value); } });
});
afterEach(async () => {
  await bed.stop();
  for (const name of ["scrollHeight", "clientHeight", "scrollTop"]) delete (HTMLElement.prototype as unknown as Record<string, unknown>)[name];
});

const imp = SEATS.imp.id;
const item = (n: number) => ({ id: `r${n}`, kind: "reply", text: `Item number ${n}.`, complete: true });
const run = (from: number, count: number) => Array.from({ length: count }, (_, at) => item(from + at));
const feed = () => document.querySelector<HTMLElement>(".transcript .feed");
const holds = (text: string) => until(() => feed()?.textContent?.includes(text), `the feed to hold ${text}`, 15_000);
const earlier = () => screen.queryByRole("button", { name: /Show earlier/ });
const jump = () => screen.queryByRole("button", { name: /Jump to latest/ });

/** A wheel or finger that reaches the top of what is held. */
function scrollToTop(): void {
  feed()!.scrollTop = 0;
  fireEvent.scroll(feed()!);
}

it("scrolling to the top reads back to the first turn, new turns never move the view, and Jump to latest returns", async () => {
  bed = await startBed({ transcript: true });
  bed.mock.setTranscript(imp, run(1, 600));
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Focus");
  await bed.pickView("Verbose");
  await holds("Item number 600.");
  expect(feed()!.textContent, "the newest page opens first, not the whole seat").not.toContain("Item number 1.");

  for (let read = 0; read < 20 && !feed()!.textContent?.includes("Item number 1."); read++) {
    // The window holds 400 rows, so a read past it drops the newest. The first row moves.
    const before = feed()!.querySelector("[data-row]")?.textContent;
    scrollToTop();
    await until(() => feed()!.querySelector("[data-row]")?.textContent !== before, `page ${read + 1} before to be read`, 15_000);
  }
  expect(feed()!.textContent, "the first turn is reachable by scrolling alone").toContain("Item number 1.");
  expect(earlier(), "nothing earlier is left to ask for").toBeNull();

  const first = feed()!.querySelector<HTMLElement>("[data-row]")!.textContent;
  bed.mock.appendTranscript(imp, run(601, 5));
  await until(jump, "the way back, once the window is held away from the newest", 15_000);
  expect(feed()!.querySelector<HTMLElement>("[data-row]")!.textContent, "a turn arriving mid-read leaves the first row alone").toBe(first);
  expect(feed()!.textContent, "the arrival is not forced into view").not.toContain("Item number 605.");

  fireEvent.click(jump()!);
  await holds("Item number 605.");
}, 90_000);
