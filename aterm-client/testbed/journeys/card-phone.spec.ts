// COI-3320 items 1 and 8: on a phone the card leaves the output readable and can fold.
import { card, expect, kindOf, quirk, SEATS, test } from "../harness.ts";
import { ClaudeAsk, MULTI } from "../scenes.ts";

const long = "A description long enough to wrap to a second line on a phone, as Claude Code's often do.";
const ask = {
  type: "ask",
  ask: {
    id: "phone-1",
    session: SEATS.imp.id,
    header: "Accent",
    question: "Which accent color should the client use for the active seat?",
    options: ["Purple", "Teal", "Black", "Gold"].map((label) => ({ label, description: long })),
    allow_other: true,
    multi: false,
  },
};
const heightOf = async (locator: ReturnType<typeof card>) => (await locator.boundingBox())!.height;

test("the card leaves the seat's output a readable slice", quirk("COI-3320 item 1"), async ({ bed }) => {
  test.skip(kindOf(test.info()) !== "phone", "phone card");
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ask);
  await expect(card(bed.page)).toBeVisible();
  const screen = (await bed.page.locator(".screen").first().boundingBox())!;
  expect(await heightOf(card(bed.page)), "the card takes more than 62% of the terminal area").toBeLessThanOrEqual(screen.height * 0.62);
  await bed.step("capped");
});

test("Hide question folds the card to a bar, and Show question brings it back", quirk("COI-3320 item 1"), async ({ bed }) => {
  test.skip(kindOf(test.info()) !== "phone", "phone card");
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ask);
  await expect(card(bed.page)).toBeVisible();
  await card(bed.page).getByRole("button", { name: "Hide question" }).click();
  await expect(card(bed.page).getByRole("button", { name: /Purple/ })).toBeHidden();
  expect(await heightOf(card(bed.page)), "a folded card is not a bar").toBeLessThanOrEqual(110);
  await expect(card(bed.page).getByRole("heading", { name: /accent color/ }), "the question is still there as one line").toBeVisible();
  await bed.step("folded");
  await card(bed.page).getByRole("button", { name: "Show question" }).click();
  await expect(card(bed.page).getByRole("button", { name: /Purple/ })).toBeVisible();
});

test("the hint in the text box fits the box", quirk("COI-3320 item 8"), async ({ bed }) => {
  test.skip(kindOf(test.info()) !== "phone", "phone card");
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ask);
  await card(bed.page).getByRole("button", { name: /Something else/ }).click();
  const field = bed.page.locator("#choice-text");
  await expect(field).toBeFocused();
  const fits = await field.evaluate((el: HTMLInputElement) => {
    const probe = document.createElement("span");
    probe.textContent = el.placeholder;
    probe.style.cssText = `font: ${getComputedStyle(el).font}; position: absolute; visibility: hidden; white-space: nowrap`;
    document.body.append(probe);
    const wanted = probe.getBoundingClientRect().width;
    probe.remove();
    return { wanted: Math.round(wanted), room: Math.round(el.clientWidth - 24) };
  });
  expect(fits.wanted, `the hint needs ${fits.wanted}px and the box has ${fits.room}px`).toBeLessThanOrEqual(fits.room);
  await expect(field, "the box it opened is below the fold").toBeInViewport();
  await bed.step("text-box");
});

test("a desktop card has no fold button", async ({ bed }) => {
  test.skip(kindOf(test.info()) !== "desktop", "desktop card");
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ask);
  await expect(card(bed.page)).toBeVisible();
  await expect(card(bed.page).getByRole("button", { name: /Hide question/ })).toHaveCount(0);
});

// COI-3772: held upright, a phone gives the card its whole width, inside the side insets.
test.describe("edge to edge on a phone held upright", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "phone card"));

  const SIDES = { left: 7, right: 11 };
  // Distance from the card to each inset edge of the window.
  const margins = (page: import("@playwright/test").Page) =>
    card(page).evaluate((el, sides) => {
      const box = el.getBoundingClientRect();
      return { left: Math.round(box.left - sides.left), right: Math.round(innerWidth - sides.right - box.right) };
    }, SIDES);
  const insets = (page: import("@playwright/test").Page) =>
    page.evaluate(({ left, right }) => {
      document.documentElement.style.setProperty("--safe-left", `${left}px`);
      document.documentElement.style.setProperty("--safe-right", `${right}px`);
    }, SIDES);

  test("a choice card runs from one edge to the other", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.push(ask);
    await expect(card(bed.page)).toBeVisible();
    await bed.step("edge-to-edge", { compare: false });
    expect(await margins(bed.page), "with no side inset set").toEqual({ left: -SIDES.left, right: -SIDES.right });
    await insets(bed.page);
    await expect.poll(() => margins(bed.page), "inside the side insets").toEqual({ left: 0, right: 0 });
  });

  test("a multi-question card does too, on every question", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    await insets(bed.page);
    bed.mock.setScene(SEATS.imp.id, new ClaudeAsk(MULTI));
    await expect(card(bed.page)).toBeVisible();
    await expect.poll(() => margins(bed.page), "question one").toEqual({ left: 0, right: 0 });
    await bed.step("multi-1", { compare: false });
    await card(bed.page).getByRole("button", { name: /Teal/ }).click();
    await expect(card(bed.page).getByRole("heading", { name: /routes/ })).toBeVisible();
    await expect.poll(() => margins(bed.page), "the multi-select").toEqual({ left: 0, right: 0 });
    await bed.step("multi-2", { compare: false });
  });
});
