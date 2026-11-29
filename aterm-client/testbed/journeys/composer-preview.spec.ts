// Journey: a pending image's middle opens it larger, its X still removes it (COI-4009).
// On a phone the X's hit area once reached the middle, so a look removed the image.
import { expect, SEATS, test } from "../harness.ts";

test.use({ mockOptions: { images: true } });

// A 1x1 PNG, enough for the picker to make a chip from.
const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==", "base64");

test("a pending image opens larger from its middle, closes three ways, and keeps the draft", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const page = bed.page;
  const input = page.locator("#composer-input");
  await input.fill("words that stay");
  await page.locator('form.composer input[type="file"]').setInputFiles({ name: "shot.png", mimeType: "image/png", buffer: PIXEL });
  const open = page.getByRole("button", { name: "Preview image 1" });
  await expect(open).toBeVisible();

  const middle = await open.evaluate((el) => {
    const box = el.getBoundingClientRect();
    return document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2)?.closest("button")?.getAttribute("aria-label");
  });
  expect(middle, "the thumbnail's middle belongs to the preview, not to Remove").toBe("Preview image 1");

  const viewer = page.getByRole("dialog", { name: "Image waiting to send" });
  const kept = async (how: string) => {
    await expect(viewer, `${how} closes the preview`).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Remove image 1" }), `${how} keeps the image`).toBeVisible();
    await expect(input, `${how} keeps the draft`).toHaveValue("words that stay");
  };

  await open.click();
  await expect(viewer).toBeVisible();
  await expect(viewer.getByRole("button", { name: "Close", exact: true })).toBeFocused();
  await bed.step("preview");
  await page.keyboard.press("Escape");
  await kept("Escape");

  await open.click();
  const stage = (await viewer.locator(".stage").boundingBox())!;
  await page.mouse.click(stage.x + 4, stage.y + 4);
  await kept("a tap outside the image");

  // By keyboard, since Safari gives a clicked button no focus to come back to.
  await open.press("Enter");
  await viewer.getByRole("button", { name: "Close", exact: true }).press("Enter");
  await kept("Close");
  await expect(open, "focus comes back to the thumbnail").toBeFocused();

  await page.getByRole("button", { name: "Remove image 1" }).click();
  await expect(open, "the X still removes it").toHaveCount(0);
});
