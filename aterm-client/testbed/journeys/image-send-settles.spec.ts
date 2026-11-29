// COI-3964: a picture the seat took settles its pending entry, with no "Not in the
// transcript yet" warning. The prompts are the shape a real claude transcript holds.
import { expect, kindOf, pickView, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { images: true, transcript: true } });

const imp = SEATS.imp.id;
const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==", "base64");
const sendingRow = (bed: Bed) => bed.page.locator('[data-row^="sending-"]');

async function send(bed: Bed, words: string): Promise<string> {
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "an earlier message", at: "2026-11-10T21:00:00Z" }]);
  await bed.openSeat(SEATS.imp);
  if (kindOf(test.info()) === "desktop") await pickView(bed.page, "Focus");
  await expect(bed.page.locator(".transcript")).toContainText("an earlier message");
  await bed.page.locator('form.composer input[type="file"]').setInputFiles({ name: "shot.png", mimeType: "image/png", buffer: PIXEL });
  await expect(bed.page.getByRole("button", { name: "Remove image 1" })).toBeVisible();
  if (words) await bed.page.locator("#composer-input").fill(words);
  await bed.page.locator("form.composer button.primary").click();
  await expect(sendingRow(bed)).toHaveCount(1);
  await expect.poll(() => bed.mock.uploads.length).toBe(1);
  return `/tmp/aterm/images/${imp}-1/upload-1.png`;
}

/** The harness writes the prompt, then the clock runs past the unsent timeout. */
async function settles(bed: Bed, id: string, text: string): Promise<void> {
  bed.mock.appendTranscript(imp, [{ id, kind: "prompt", text, at: new Date().toISOString() }]);
  await expect(sendingRow(bed), "the pending entry stayed after the seat took it").toHaveCount(0, { timeout: 6000 });
  await expect(bed.page.locator(`[data-row="${id}"]`)).toHaveCount(1);
  await bed.page.clock.fastForward(31_000);
  await expect(bed.page.getByText("Not in the transcript yet")).toHaveCount(0);
}

test("a picture sent with no words settles on claude's marker and path", async ({ bed }) => {
  await bed.page.clock.install();
  const path = await send(bed, "");
  await settles(bed, "p2", `[Image #6][Attached image: ${path}]`);
  await bed.step("image-only-settled", { compare: false });
});

test("a picture sent with words settles on claude's marker, path and words", async ({ bed }) => {
  await bed.page.clock.install();
  const path = await send(bed, "what is this icon");
  await settles(bed, "p3", `[Image #1][Attached image: ${path}] what is this icon`);
  await expect(bed.page.locator('.transcript .turn.me[data-row="p3"]')).toContainText("what is this icon");
  await bed.step("image-words-settled", { compare: false });
});
