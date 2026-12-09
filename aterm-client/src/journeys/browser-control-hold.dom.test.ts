// COI-4097: a person who takes control of a seat's browser keeps it until they hand it
// back, and a click on a page the seat is driving visibly takes control, never silently.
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

/** The seat's Browser tab on a page the seat is driving, one frame drawn. */
async function openPage() {
  bed = await startBed({ device: "phone" });
  bed.mock.loadPage(SEATS.beetle.id, { url: "https://example.com/", title: "Example Domain" });
  await bed.openSeat(SEATS.beetle);
  await openSideTab(bed, "Browser");
  await until(() => bed.mock.browserCalls.some((call) => call.type === "browser_watch" && call.session === SEATS.beetle.id), "the page to be watched");
  bed.mock.push({ type: "browser_frame", session: SEATS.beetle.id, data: JPEG, metadata, seq: 1 });
  const pane = await until(() => screen.queryByRole("application", { name: /Example Domain/ }), "the page's pane");
  await until(() => pane.querySelector("img"), "a frame drawn");
  return pane;
}
const bars = (text: string | RegExp) => screen.queryAllByRole("status").filter((each) => (typeof text === "string" ? each.textContent?.includes(text) : text.test(each.textContent ?? "")));
const handedBack = () => bed.mock.browserCalls.filter((call) => (call.type === "browser_control" && call.take === false) || call.type === "browser_unwatch");

it("control taken stays taken for a minute while the seat keeps working", async () => {
  await openPage();
  fireEvent.click(screen.getByRole("button", { name: "Take control" }));
  await until(() => bars("You have control.").length === 1, "the control bar");

  // Every 2s: the seat's line moves, its agent reaches for the page, a frame lands.
  let landed = 0;
  for (let tick = 1; tick <= 30; tick++) {
    bed.mock.patchSession(SEATS.beetle.id, { state: "busy", activity: `step ${tick}` });
    if (bed.mock.agentActs(SEATS.beetle.id, { url: `https://example.com/${tick}`, title: "Example Domain" })) landed++;
    bed.mock.push({ type: "browser_frame", session: SEATS.beetle.id, data: JPEG, metadata, seq: 1 + tick });
    await vi.advanceTimersByTimeAsync(2000);
    await pause(10);
  }

  expect(bars("You have control."), "still held after 60 seconds").toHaveLength(1);
  expect(landed, "the agent's actions were refused, not landed").toBe(0);
  expect(handedBack(), "no hand back was sent by the page").toEqual([]);
  const handBack = screen.getByRole("button", { name: /^Hand back to/ });

  // Handing back is the person's act, and then the agent's action lands.
  fireEvent.click(handBack);
  await until(() => bars(/is driving\./).length === 1, "the bar to say the seat is driving");
  expect(bed.mock.agentActs(SEATS.beetle.id, { url: "https://example.com/after", title: "After" })).toBe(true);
}, 30_000);

it("a click on a page the seat is driving takes control, and the bar says so", async () => {
  const pane = await openPage();
  await until(() => bars(/is driving\./).length === 1, "the bar to say the seat is driving");
  fireEvent.pointerDown(pane, { clientX: 100, clientY: 100, button: 0 });
  fireEvent.mouseDown(pane, { clientX: 100, clientY: 100, button: 0 });
  fireEvent.mouseUp(pane, { clientX: 100, clientY: 100, button: 0 });
  fireEvent.click(pane, { clientX: 100, clientY: 100 });
  await expect.poll(() => bed.mock.browserCalls.some((call) => call.type === "browser_control" && call.take === true)).toBe(true);
  await until(() => bars("You have control.").length === 1, "the bar to say you have control");
});
