// COI-3904: Escape and Back take a seat to Seats. Escape never takes a key the seat
// needs, a draft is let go of first and kept, and what is open over the seat goes first.
import type { Page } from "@playwright/test";
import { card, expect, kindOf, SEATS, test, type Bed, openSideTab } from "../harness.ts";

const seats = (page: Page) => page.getByRole("region", { name: "Seats", exact: true });
const composer = (page: Page) => page.getByRole("textbox", { name: /^Message / });
const onSeat = (bed: Bed) => expect(bed.page.locator(".xterm-rows").first());

test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "desktop and phone widths"));

test("Escape from a seat goes to Seats", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await bed.page.locator("body").focus();
  await bed.page.keyboard.press("Escape");
  await expect(seats(bed.page)).toBeVisible();
  await expect(bed.page.locator(".xterm-rows")).toHaveCount(0);
});

test("Back from a seat goes to Seats and stays in the app, and Forward returns", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const app = new URL(bed.page.url()).origin;
  await bed.page.goBack();
  await expect(seats(bed.page)).toBeVisible();
  expect(new URL(bed.page.url()).origin, "Back stays in the app").toBe(app);
  await bed.page.goForward();
  await onSeat(bed).toBeVisible();
});

test("Back from a second seat goes to Seats, not the first seat", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await bed.switchSeat(SEATS.beetle);
  await expect(bed.page.getByRole("heading", { name: SEATS.beetle.name })).toBeVisible();
  await bed.page.goBack();
  await expect(seats(bed.page)).toBeVisible();
});

test("a seat that ended is not returned to by Forward", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await bed.page.goBack();
  await expect(seats(bed.page)).toBeVisible();
  bed.mock.endSession(SEATS.imp.id);
  // The page hears of the end before Forward is pressed.
  await expect(seats(bed.page).getByRole("button", { name: new RegExp(SEATS.imp.name) })).toHaveCount(0);
  await bed.page.goForward();
  await expect(seats(bed.page)).toBeVisible();
});

test("in the seat's terminal Escape goes to the seat and does not leave it", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await bed.page.locator(".xterm").first().click();
  await expect(bed.page.locator(".xterm-helper-textarea").first()).toBeFocused();
  await bed.page.keyboard.press("Escape");
  await expect.poll(() => bed.mock.typed(SEATS.imp.id).join(""), { message: "the seat got Escape" }).toContain("\x1b");
  await onSeat(bed).toBeVisible();
  await expect(seats(bed.page)).toHaveCount(0);
});

test("with a draft the first Escape lets go of the composer, the second goes to Seats, and the draft is kept", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await composer(bed.page).fill("half a thought");
  await composer(bed.page).focus();
  await bed.page.keyboard.press("Escape");
  await expect(composer(bed.page), "focus left the composer").not.toBeFocused();
  await onSeat(bed).toBeVisible();
  await expect(composer(bed.page)).toHaveValue("half a thought");
  await bed.page.keyboard.press("Escape");
  await expect(seats(bed.page)).toBeVisible();
  await seats(bed.page).getByRole("button", { name: new RegExp(SEATS.imp.name) }).first().click();
  await expect(composer(bed.page), "the draft came back with the seat").toHaveValue("half a thought");
});

test("with focus in a card, Escape stays with the card and does not leave the seat", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.push({
    type: "ask",
    ask: { id: "ask-esc", session: SEATS.imp.id, header: "Scope", question: "Pinned or behind a button?", options: [{ label: "Pinned" }, { label: "Behind a button" }], multi: false },
  });
  await expect(card(bed.page)).toBeVisible();
  await card(bed.page).getByRole("button", { name: /Pinned/ }).focus();
  await bed.page.keyboard.press("Escape");
  await onSeat(bed).toBeVisible();
  await expect(seats(bed.page)).toHaveCount(0);
});

test.describe("on a desktop", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "the Mac app's keys"));

  test("Cmd-[ goes to Seats and Cmd-] comes back", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    await bed.page.locator("body").focus();
    await bed.page.keyboard.press("Meta+BracketLeft");
    await expect(seats(bed.page)).toBeVisible();
    await bed.page.keyboard.press("Meta+BracketRight");
    await onSeat(bed).toBeVisible();
  });
});

test.describe("on a phone", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the sheet below the seat"));

  test("a raised sheet closes first, and the next Escape goes to Seats", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    await openSideTab(bed.page, "Messages");
    await expect(bed.page.getByRole("button", { name: "Close the side panel" })).toBeVisible();
    await bed.page.locator("body").focus();
    await bed.page.keyboard.press("Escape");
    await expect(bed.page.getByRole("button", { name: "Close the side panel" }), "the sheet went down").toBeHidden();
    await onSeat(bed).toBeVisible();
    await bed.page.keyboard.press("Escape");
    await expect(seats(bed.page)).toBeVisible();
  });
});
