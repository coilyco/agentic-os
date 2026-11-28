// COI-3906: on a phone the waiting-seat toast floated 64px down, could not be
// swiped away, and was gone before Kai could tap Open. It now sits on the top
// edge, follows a swipe, and stays 8 seconds, longer while held.
import { expect, kindOf, SEATS, test, type Bed } from "../harness.ts";

test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the toast is for a touch screen"));

const toast = (bed: Bed) => bed.page.locator(".toast");

/** A seat starts asking once the first moments after attach have settled. */
async function raise(bed: Bed) {
  await bed.page.clock.install();
  await bed.openSeat(SEATS.imp);
  // The pointer waits off the banner, so only a journey's own drag holds it.
  await bed.page.mouse.move(1, bed.page.viewportSize()!.height - 1);
  await expect.poll(() => bed.mock.idleMs(), { timeout: 15000 }).toBeGreaterThan(1500);
  await bed.page.clock.runFor(2500);
  await ask(bed, "toast-1");
}

async function ask(bed: Bed, id: string, session: string = SEATS.beetle.id) {
  bed.mock.push({
    type: "ask",
    ask: { id, session, header: "Scope", question: "Which scope?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false },
  });
  await expect(toast(bed)).toBeVisible();
}

/** Drags the toast's text by (dx, dy), in the steps a finger would take. */
async function drag(bed: Bed, dx: number, dy: number, release = true) {
  const box = (await bed.page.locator(".toast .text").boundingBox())!;
  const x = box.x + box.width / 2;
  const y = box.y + box.height / 2;
  await bed.page.mouse.move(x, y);
  await bed.page.mouse.down();
  for (let i = 1; i <= 8; i++) await bed.page.mouse.move(x + (dx * i) / 8, y + (dy * i) / 8);
  if (release) await bed.page.mouse.up();
}

test("the toast sits on the top edge, across the screen", async ({ bed }) => {
  await raise(bed);
  const box = (await toast(bed).boundingBox())!;
  const width = bed.page.viewportSize()!.width;
  expect(box.y, "the toast touches the top edge").toBe(0);
  expect(Math.round(box.x)).toBe(0);
  expect(Math.round(box.width)).toBe(width);
  await expect(bed.page.getByRole("button", { name: /^Open: Beetle-Ox is asking/ })).toBeVisible();
  await expect(bed.page.getByRole("button", { name: "Dismiss" })).toBeVisible();
  for (const name of [/^Open: /, /^Dismiss$/]) {
    const target = (await bed.page.getByRole("button", { name }).boundingBox())!;
    expect(target.width, `${name} is a 44px target`).toBeGreaterThanOrEqual(44);
    expect(target.height, `${name} is a 44px target`).toBeGreaterThanOrEqual(44);
  }
  await bed.step("toast-anchored", { compare: false });
});

test("a sideways swipe dismisses it, and a short drag springs back", async ({ bed }) => {
  await raise(bed);
  await drag(bed, 30, 0);
  await expect(toast(bed)).toBeVisible();
  await expect.poll(async () => (await toast(bed).boundingBox())!.x).toBe(0);
  await drag(bed, 160, 0);
  await expect(toast(bed)).toHaveCount(0);
});

test("an upward swipe dismisses it", async ({ bed }) => {
  await raise(bed);
  await drag(bed, 0, -60);
  await expect(toast(bed)).toHaveCount(0);
});

test("it stays past the old 6 seconds, and leaves after 8 untouched", async ({ bed }) => {
  await raise(bed);
  await bed.page.clock.runFor(6500);
  await expect(toast(bed)).toBeVisible();
  await bed.page.clock.runFor(2000);
  await expect(toast(bed)).toHaveCount(0);
});

test("a finger on it holds it, and lifting starts the 8 seconds again", async ({ bed }) => {
  await raise(bed);
  await bed.page.clock.runFor(4000);
  await drag(bed, 4, 0, false);
  await bed.page.clock.runFor(20000);
  await expect(toast(bed), "held while touched").toBeVisible();
  await bed.page.mouse.up();
  await bed.page.mouse.move(1, bed.page.viewportSize()!.height - 1);
  await bed.page.clock.runFor(7000);
  await expect(toast(bed)).toBeVisible();
  await bed.page.clock.runFor(1500);
  await expect(toast(bed)).toHaveCount(0);
});

test("Dismiss clears it by keyboard, and Open still opens the seat", async ({ bed }) => {
  await raise(bed);
  await bed.page.getByRole("button", { name: "Dismiss" }).focus();
  await bed.page.keyboard.press("Enter");
  await expect(toast(bed)).toHaveCount(0);
  // Beetle-Ox still waits on the same question, so only a new seat asking is news.
  // The toast names the first seat waiting and counts the rest, so Open opens Beetle-Ox.
  await ask(bed, "toast-2", SEATS.turtle.id);
  await expect(bed.page.getByText("Beetle-Ox is asking, and 1 more waiting")).toBeVisible();
  await bed.page.getByRole("button", { name: /^Open: / }).click();
  await expect(bed.page.getByRole("heading", { name: SEATS.beetle.name, level: 1 })).toBeAttached();
  await expect(toast(bed)).toHaveCount(0);
});

// An app put away does not spend the toast, so it is up when Kai comes back.
test("a backgrounded app does not spend the 8 seconds", async ({ bed }) => {
  await raise(bed);
  const setHidden = (hidden: boolean) =>
    bed.page.evaluate((value) => {
      Object.defineProperty(document, "hidden", { configurable: true, get: () => value });
      document.dispatchEvent(new Event("visibilitychange"));
    }, hidden);
  await setHidden(true);
  await bed.page.clock.runFor(20_000);
  await setHidden(false);
  await expect(toast(bed), "gone while the app was away").toBeVisible();
  await bed.page.clock.runFor(7_000);
  await expect(toast(bed)).toBeVisible();
  await bed.page.clock.runFor(1_500);
  await expect(toast(bed)).toHaveCount(0);
});
