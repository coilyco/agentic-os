// COI-3906: on a phone the toast floated 64px down, could not be swiped away, and was
// gone before Kai could tap Open. It now follows a swipe, and stays 8 seconds, longer
// while held. Where it sits and the 44px targets are layout, so not here.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

const toast = () => document.querySelector<HTMLElement>(".toast");
const button = (name: RegExp | string) => screen.getByRole("button", { name });

/** Seconds of the clock, a second at a time so the page's own timers run between. */
async function advance(ms: number): Promise<void> {
  for (let spent = 0; spent < ms; spent += 500) {
    await vi.advanceTimersByTimeAsync(500);
    await pause(10);
  }
}

async function ask(id: string, session: string = SEATS.beetle.id): Promise<void> {
  bed.mock.push({
    type: "ask",
    ask: { id, session, header: "Scope", question: "Which scope?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
  });
  await until(toast, "the toast", 6000);
}

/** A seat starts asking once the first moments after attach have settled. */
async function raise(): Promise<void> {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  await advance(2500);
  await ask("toast-1");
}

/** Drags the toast's text by (dx, dy) in the steps a finger would take. */
function drag(dx: number, dy: number, release = true): void {
  const text = document.querySelector<HTMLElement>(".toast .text")!;
  const at = { pointerId: 1, clientX: 100, clientY: 100 };
  fireEvent.pointerDown(text, at);
  for (let i = 1; i <= 8; i++) fireEvent.pointerMove(text, { ...at, clientX: 100 + (dx * i) / 8, clientY: 100 + (dy * i) / 8 });
  if (release) fireEvent.pointerUp(text, { ...at, clientX: 100 + dx, clientY: 100 + dy });
}

it("names the seat asking, and offers Open and Dismiss", async () => {
  await raise();
  expect(button(/^Open: Beetle-Ox is asking/)).toBeTruthy();
  expect(button("Dismiss")).toBeTruthy();
});

it("is dismissed by a sideways swipe, and a short drag springs back", async () => {
  await raise();
  drag(30, 0);
  expect(toast(), "a short drag dismissed it").toBeTruthy();
  drag(160, 0);
  await until(() => !toast(), "the swipe to dismiss it");
});

it("is dismissed by an upward swipe", async () => {
  await raise();
  drag(0, -60);
  await until(() => !toast(), "the swipe up to dismiss it");
});

it("stays past the old 6 seconds, and leaves after 8 untouched", async () => {
  await raise();
  await advance(6500);
  expect(toast()).toBeTruthy();
  await advance(2000);
  expect(toast(), "still up after 8 seconds").toBeNull();
});

it("is held by a finger, and lifting starts the 8 seconds again", async () => {
  await raise();
  await advance(4000);
  drag(4, 0, false);
  await advance(20_000);
  expect(toast(), "gone while touched").toBeTruthy();
  const text = document.querySelector<HTMLElement>(".toast .text")!;
  fireEvent.pointerUp(text, { pointerId: 1, clientX: 104, clientY: 100 });
  fireEvent.pointerLeave(text);
  await advance(7000);
  expect(toast()).toBeTruthy();
  await advance(1500);
  expect(toast(), "still up 8 seconds after the lift").toBeNull();
});

it("is cleared by Dismiss from the keyboard, and Open still opens the seat", async () => {
  await raise();
  const dismiss = button("Dismiss");
  dismiss.focus();
  fireEvent.click(dismiss);
  await until(() => !toast(), "the toast to clear");
  // Beetle-Ox still waits on the same question, so only a new seat asking is news.
  await ask("toast-2", SEATS.turtle.id);
  expect(screen.getByText("Beetle-Ox is asking, and 1 more waiting")).toBeTruthy();
  fireEvent.click(button(/^Open: /));
  await until(() => screen.queryByRole("heading", { name: SEATS.beetle.name, level: 1 }), "Beetle-Ox's seat");
  await until(() => !toast(), "the toast to go");
});

it("does not spend the 8 seconds while the app is put away", async () => {
  await raise();
  const setHidden = (hidden: boolean) => {
    Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
    document.dispatchEvent(new Event("visibilitychange"));
  };
  setHidden(true);
  await advance(20_000);
  setHidden(false);
  expect(toast(), "gone while the app was away").toBeTruthy();
  await advance(7000);
  expect(toast()).toBeTruthy();
  await advance(1500);
  expect(toast()).toBeNull();
});
