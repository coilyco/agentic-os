// COI-3952: a code block in a reply carries a Copy button that copies its exact text.
import type { Page } from "@playwright/test";
import { expect, kindOf, pickView, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { transcript: true } });

const imp = SEATS.imp.id;
// A first line long enough to reach the corner at any width, and an indented second line.
const CODE = "just aterm-client-gate && just aterm-client-testbed --project=phone-320 --grep code-copy\n  echo done";
const REPLY = ["Run this from the repo root:", "", "```sh", CODE, "```", "", "Then push."].join("\n");

type Clip = "write" | "refuse";

async function stubClipboard(page: Page, mode: Clip) {
  await page.addInitScript((refuse) => {
    const w = window as unknown as { __copied?: string };
    const writeText = async (text: string) => {
      if (refuse) throw new DOMException("Write permission denied.", "NotAllowedError");
      w.__copied = text;
    };
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
  }, mode === "refuse");
}

async function open(bed: Bed, info: import("@playwright/test").TestInfo, mode: Clip) {
  await stubClipboard(bed.page, mode);
  bed.mock.setTranscript(imp, [
    { id: "p1", kind: "prompt", text: "How do I run the gate?" },
    { id: "r1", kind: "reply", text: REPLY, complete: true },
  ]);
  await bed.openSeat(SEATS.imp);
  if (kindOf(info) === "desktop") await pickView(bed.page, "Focus");
  const block = bed.page.locator(".transcript .code");
  await expect(block).toHaveCount(1);
  return block;
}

const copied = (page: Page) => page.evaluate(() => (window as unknown as { __copied?: string }).__copied);

test("Copy puts exactly the block's text on the clipboard and says Copied", async ({ bed }, info) => {
  test.skip(kindOf(info) === "landscape", "portrait sizes");
  const block = await open(bed, info, "write");
  const button = block.getByRole("button", { name: "Copy" });
  await expect(button, "shown without a hover").toBeVisible();

  // The button sits above the first line, never on it, at every width.
  const [buttonBox, lineTop] = [await button.boundingBox(), await block.locator("code").evaluate((el) => {
    const range = document.createRange();
    range.setStart(el.firstChild!, 0);
    range.setEnd(el.firstChild!, 1);
    return range.getBoundingClientRect().top;
  })];
  expect(buttonBox!.y + buttonBox!.height, "clear of the first line").toBeLessThanOrEqual(lineTop);
  await bed.step("code-block", { compare: false });

  await button.click();
  await expect(block.getByRole("button", { name: "Copied" })).toBeVisible();
  expect(await copied(bed.page), "no language label, no trailing newline").toBe(CODE);
  await expect(bed.page.getByRole("status").filter({ hasText: "Copied the code block." })).toHaveCount(1);
  await expect(block.getByRole("button", { name: "Copy" }), "goes back to Copy").toBeVisible({ timeout: 5000 });
});

test("from the keyboard, with a visible focus ring", async ({ bed }, info) => {
  test.skip(kindOf(info) !== "desktop", "a keyboard");
  const block = await open(bed, info, "write");
  const button = block.getByRole("button", { name: "Copy" });
  await button.focus();
  await bed.page.keyboard.press("Shift+Tab");
  await bed.page.keyboard.press("Tab");
  await expect(button).toBeFocused();
  expect(await button.evaluate((el) => getComputedStyle(el).outlineStyle), "a focus ring").not.toBe("none");
  await bed.step("focused", { compare: false });
  await bed.page.keyboard.press("Enter");
  await expect(block.getByRole("button", { name: "Copied" })).toBeVisible();
  expect(await copied(bed.page)).toBe(CODE);
});

test("where the clipboard is refused, the block's text is selected instead", async ({ bed }, info) => {
  test.skip(kindOf(info) === "landscape", "portrait sizes");
  const block = await open(bed, info, "refuse");
  await block.getByRole("button", { name: "Copy" }).click();
  await expect(block.getByRole("button", { name: "Selected" })).toBeVisible();
  expect(await bed.page.evaluate(() => window.getSelection()?.toString())).toBe(CODE);
  await expect(bed.page.getByRole("status").filter({ hasText: "The code is selected, so copy it by hand." })).toHaveCount(1);
  await bed.step("selected", { compare: false });
});

// The pin shows on the raw screen, which a seat with no readable transcript opens on.
test.describe("with no transcript", () => {
  test.use({ mockOptions: {} });

  test("the last reply's sheet carries the same button", async ({ bed }, info) => {
    test.skip(kindOf(info) !== "phone", "a phone pins the reply");
    await stubClipboard(bed.page, "write");
    await bed.openSeat(SEATS.imp);
    bed.mock.setLastReply(imp, { text: REPLY, ageSeconds: 20 });
    await bed.page.getByRole("button", { name: /Last reply from Imp-Dragonfly/ }).click();
    const text = bed.page.getByRole("region", { name: /Full text of the last reply/ });
    await text.getByRole("button", { name: "Copy" }).click();
    await expect(text.getByRole("button", { name: "Copied" })).toBeVisible();
    expect(await copied(bed.page)).toBe(CODE);
    await bed.step("sheet-copied", { compare: false });
  });
});
