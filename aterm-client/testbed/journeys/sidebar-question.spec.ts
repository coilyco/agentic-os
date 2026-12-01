// COI-3865: beside the seat, a question is pinned atop the side panel, so the terminal is
// uncovered and a file the seat focused stays in view under it. One menu button picks
// the tab at every width (COI-4144). The host's frames are scripted here.
import { readFileSync } from "node:fs";
import { expect, kindOf, SEATS, test, type Bed, openSideTab } from "../harness.ts";

test.use({ mockOptions: { media: true } });

const imp = SEATS.imp.id;
const picture = { name: "frame2.jpg", mime: "image/jpeg", kind: "image" as const, bytes: readFileSync(new URL("../fixtures/media/frame2.jpg", import.meta.url)) };
const ask = (id: string, question = "Which frame goes on the sticker?") => ({
  type: "ask",
  ask: { id, session: imp, header: "Sticker", question, options: [{ label: "This one", description: "" }, { label: "Another", description: "" }], allow_other: false, multi: false },
});
const pinned = (bed: Bed) => bed.page.locator("aside.panel .question");
const switcher = (bed: Bed) => bed.page.locator("#side-switch");

test.describe("beside the seat", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "the panel beside the seat"));

  test("a question is pinned atop the side panel, opens it, and leaves the terminal uncovered", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    await expect(bed.page.locator("aside.panel")).toHaveCount(0);
    bed.mock.push(ask("pinned"));
    await expect(pinned(bed).getByText("Which frame goes on the sticker?"), "the panel opened on the question").toBeVisible();
    await expect(bed.page.locator('.overlay[data-card="daemon"]'), "nothing over the terminal").toHaveCount(0);
    await bed.step("pinned", { compare: false });
    await pinned(bed).getByRole("button", { name: /This one/ }).click();
    await expect.poll(() => bed.mock.answers.at(-1)?.ask_id).toBe("pinned");
    await expect(pinned(bed)).toHaveCount(0);
  });

  test("closing the panel never hides a waiting question: it goes back over the terminal", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.push(ask("closed"));
    await expect(pinned(bed)).toBeVisible();
    await bed.page.getByRole("button", { name: "Close the side panel" }).click();
    await expect(bed.page.locator('.overlay[data-card="daemon"]').getByText("Which frame goes on the sticker?")).toBeVisible();
  });

  test("the file a seat focused stays in view under its question", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.shareMedia(imp, picture, { focus: true });
    bed.mock.push(ask("with-file"));
    const question = pinned(bed).getByText("Which frame goes on the sticker?");
    const image = bed.page.getByRole("region", { name: "Files Imp-Dragonfly shared" }).getByRole("img", { name: "frame2.jpg" });
    await expect(question).toBeVisible();
    await expect(image).toBeVisible();
    const top = (await question.boundingBox())!;
    const below = (await image.boundingBox())!;
    expect(below.y, "the file sits under the question").toBeGreaterThan(top.y + top.height);
    expect(below.y + below.height, "and inside the window").toBeLessThanOrEqual(bed.page.viewportSize()!.height + 1);
    await bed.step("question and file", { compare: false });
  });
});

test.describe("on a phone", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the sheet below the split"));

  test("a question keeps its card over the terminal, with nothing pinned in the sheet", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.push(ask("phone"));
    await expect(bed.page.locator('.overlay[data-card="daemon"]').getByText("Which frame goes on the sticker?")).toBeVisible();
    await expect(pinned(bed)).toHaveCount(0);
  });

  test("five tabs at 320px either fit or fold, and nothing runs off the screen", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.shareMedia(imp, picture);
    await openSideTab(bed.page, "Messages");
    const width = bed.page.viewportSize()!.width;
    // A wider font on one platform folds what fits on another, so either is right.
    await expect(bed.page.locator("aside.panel").getByRole("tab").or(switcher(bed)).first()).toBeVisible();
    if (await switcher(bed).count()) {
      await expect(bed.page.locator("aside.panel").getByRole("tab")).toHaveCount(0);
      const box = (await switcher(bed).boundingBox())!;
      expect(box.x + box.width).toBeLessThanOrEqual(width + 1);
      return;
    }
    await expect(bed.page.getByRole("tab")).toHaveCount(5);
    for (const tab of await bed.page.getByRole("tab").all()) {
      const box = (await tab.boundingBox())!;
      expect(box.x + box.width, "every tab on screen").toBeLessThanOrEqual(width + 1);
    }
  });
});

test.describe("a narrow panel beside the seat", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "a panel dragged narrow"));
  test.beforeEach(async ({ bed }) => {
    await bed.page.addInitScript(() => localStorage.setItem("aterm.side-width.v1", "280"));
  });

  test("one menu the keyboard can drive picks the tab, and stays one button when the panel widens", async ({ bed, browserName }) => {
    await bed.openSeat(SEATS.imp);
    bed.mock.shareMedia(imp, picture);
    bed.mock.push(ask("narrow"));
    await expect(switcher(bed), "five tabs fold").toBeVisible();
    await expect(bed.page.locator("aside.panel").getByRole("tab")).toHaveCount(0);
    await switcher(bed).click();
    const menu = bed.page.getByRole("menu", { name: "Side panel views" });
    await expect(menu.getByRole("menuitemradio")).toHaveCount(5);
    for (const item of await menu.getByRole("menuitemradio").all()) expect((await item.boundingBox())!.height, "44px targets").toBeGreaterThanOrEqual(44);
    await bed.step("menu", { compare: false });
    await menu.getByRole("menuitemradio", { name: /Views/ }).click();
    await expect(menu).toHaveCount(0);
    await expect(switcher(bed)).toContainText("Views");
    await expect(bed.page.locator("#side-panel")).toHaveAttribute("data-tab", "views");
    if (browserName === "chromium") {
      await switcher(bed).focus();
      await bed.page.keyboard.press("Enter");
      await bed.page.keyboard.press("ArrowDown");
      await bed.page.keyboard.press("Enter");
      await expect(bed.page.locator("#side-panel")).toHaveAttribute("data-tab", "browser");
      await expect(switcher(bed), "focus returns to the menu button").toBeFocused();
      await bed.page.keyboard.press("Enter");
      await bed.page.keyboard.press("Escape");
      await expect(menu, "Escape puts the menu away").toHaveCount(0);
      await expect(bed.page.locator("aside.panel"), "and leaves the panel open").toBeVisible();
    }
    await bed.page.getByRole("separator").first().dblclick();
    await expect(switcher(bed), "a wider panel keeps the one button").toBeVisible();
    await expect(bed.page.locator("aside.panel").getByRole("tab"), "and grows no row of tabs").toHaveCount(0);
  });
});
