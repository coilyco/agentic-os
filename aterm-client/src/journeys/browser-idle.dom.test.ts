// COI-3823: Chromium casts only what repaints, so a still page sends no frames, and an
// idle live page must never read as a stalled stream. COI-3825: a page that leaves the
// daemon's probe unanswered does, and the strip clears when it answers.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { fireEvent, openSideTab, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
const realTimeout = globalThis.setTimeout.bind(globalThis);
const pause = (ms: number) => new Promise((done) => realTimeout(done, ms));
beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] }));
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

// A 4x4 JPEG, the shape of a real `browser_frame`'s data.
const JPEG = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAoHBwgHBgoICAgLCgoLDhgQDg0NDh0VFhEYIx8lJCIfIiEmKzcvJik0KSEiMEExNDk7Pj4+JS5ESUM8SDc9Pjv/2wBDAQoLCw4NDhwQEBw7KCIoOzs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozv/wAARCAAEAAQDASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAf/xAAUEAEAAAAAAAAAAAAAAAAAAAAA/8QAFAEBAAAAAAAAAAAAAAAAAAAAAv/EABQRAQAAAAAAAAAAAAAAAAAAAAD/2gAMAwEAAhEDEQA/AK0ABP/Z";
const metadata = { offset_top: 0, page_scale_factor: 1, device_width: 390, device_height: 844, scroll_offset_x: 0, scroll_offset_y: 0, timestamp: 0 };

/** The seat's Browser tab open on a live page holding one frame. */
async function openPage(options: Parameters<typeof startBed>[0] = {}) {
  bed = await startBed({ device: "phone", ...options });
  bed.mock.loadPage(SEATS.beetle.id, { url: "https://example.com/", title: "Example Domain" });
  await bed.openSeat(SEATS.beetle);
  await openSideTab(bed, "Browser");
  await until(() => bed.mock.browserCalls.some((call) => call.type === "browser_watch" && call.session === SEATS.beetle.id), "the page to be watched");
  // Stamped with the page's clock, as Chromium stamps a frame with when it painted it.
  bed.mock.push({ type: "browser_frame", session: SEATS.beetle.id, data: JPEG, metadata: { ...metadata, timestamp: Date.now() / 1000 }, seq: 1 });
  const pane = await until(() => screen.queryByRole("application", { name: /Example Domain/ }), "the page's pane");
  await until(() => pane.querySelector("img"), "a frame drawn");
  return pane;
}

/** A second at a time, so the connection probe's real reply lands inside its deadline. */
async function wait(seconds: number) {
  for (let second = 0; second < seconds; second++) {
    await vi.advanceTimersByTimeAsync(1000);
    await pause(20);
  }
}
const strip = (text: string) => screen.queryAllByRole("status").filter((each) => each.textContent?.includes(text));

it("a page that stops answering shows one strip, and it clears with no tap when the page answers", async () => {
  await openPage();
  await wait(40);
  expect(strip("The page stopped answering.")).toHaveLength(0);

  bed.mock.setStalled(SEATS.beetle.id, true);
  await until(() => strip("The page stopped answering.").length === 1, "one strip while the page is hung", 15_000);
  const hung = strip("The page stopped answering.")[0]!;
  // The installed clock also flows between steps, so the age is 40s and a little more.
  expect(hung.textContent).toMatch(/Last picture (4\d|5\d)s ago\./);
  expect(hung.textContent).toContain("A script stuck in a loop, or a dialog open on the page, does this.");
  expect(hung.textContent, "a host without browser-close names no Close page").not.toContain("Close page");
  await wait(80);
  expect(strip("The page stopped answering.")[0]!.textContent, "the picture's age keeps time while it hangs").toContain("Last picture 2m ago.");

  bed.mock.setStalled(SEATS.beetle.id, false);
  await until(() => strip("The page stopped answering.").length === 0, "the strip to clear with no tap", 15_000);
  expect(strip("The page is answering again."), "a screen reader hears it answer").toHaveLength(1);
}, 60_000);

it("a hung page on a host that closes pages names Close page, and closing it ends the strip", async () => {
  await openPage({ browserClose: true });
  bed.mock.setStalled(SEATS.beetle.id, true);
  await until(() => strip("The page stopped answering.").length === 1, "the strip", 15_000);
  expect(strip("The page stopped answering.")[0]!.textContent).toContain("Close page ends it.");
  // The seat drives this page, so Close page asks first, as on any page.
  fireEvent.click(screen.getByRole("button", { name: "Close page" }));
  fireEvent.click(await screen.findByRole("button", { name: "Close it anyway" }));
  await until(() => bed.mock.browserCalls.some((call) => call.type === "browser_close" && call.session === SEATS.beetle.id), "the close to be sent");
  await until(() => strip("The page stopped answering.").length === 0, "the strip to end");
  await until(() => screen.queryByText(/You closed the page\./), "the closing line");
}, 60_000);

it("an idle live page shows no stall warning however long it sits", async () => {
  const pane = await openPage();
  // One frame, then nothing for 30 seconds, as a page nobody touches sends.
  await wait(30);
  expect(pane.querySelector("img"), "the last frame stays drawn").not.toBeNull();
  expect(screen.queryByText(/stalled/i), "a still page is not a stalled stream").toBeNull();
}, 60_000);
