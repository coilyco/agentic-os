// COI-3896: shared files are a small chip at the transcript's bottom right showing
// the newest file, not a full-width row above the composer.
import { readFileSync } from "node:fs";
import { expect, kindOf, pickView, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { media: true, transcript: true } });
test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "landscape is its own journey"));

const imp = SEATS.imp.id;
const png = readFileSync(new URL("../fixtures/media/frame1.png", import.meta.url));
const chip = (bed: Bed) => bed.page.getByRole("button", { name: /shared \d+ files?/ });

test("the chip sits at the transcript's bottom right, small, and shows the image itself", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  await expect(chip(bed)).toBeVisible();
  const box = (await chip(bed).boundingBox())!;
  const screen = (await bed.page.locator(".screen").boundingBox())!;
  expect(box.width, "a chip, not a row").toBeLessThan(screen.width / 2);
  expect(box.height).toBeGreaterThanOrEqual(44);
  expect(Math.round(screen.x + screen.width - (box.x + box.width)), "at the right edge").toBeLessThanOrEqual(24);
  expect(Math.round(screen.y + screen.height - (box.y + box.height)), "at the bottom edge").toBeLessThanOrEqual(24);
  const look = chip(bed).locator("img");
  await expect(look).toBeVisible();
  expect(await look.evaluate((img: HTMLImageElement) => img.naturalWidth), "the newest file's own pixels").toBe(320);
  await expect(chip(bed)).toHaveAccessibleName("Imp-Dragonfly shared 1 file, 1 new. Open in Files");
  const last = bed.page.locator(".transcript .feed > *").last();
  // An empty Focus keeps its transcript out of sight (COI-4091).
  if (await last.isVisible()) {
    const end = (await last.boundingBox())!;
    expect(end.y + end.height, "the transcript's last line scrolls clear of the chip").toBeLessThanOrEqual(box.y + 1);
  }
  await bed.step("chip-image", { compare: false });
});

test("a zip shows a zip, and the count and new badge follow", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  bed.mock.shareMedia(imp, { name: "pack.zip", mime: "application/zip", kind: "file", bytes: Buffer.from("PK") });
  await expect(chip(bed)).toHaveAccessibleName(/shared 2 files, 2 new/);
  await expect(chip(bed).locator("img"), "the picture goes when the newest is not an image").toHaveCount(0);
  await expect(chip(bed).locator(".new")).toHaveText("2");
  await expect(chip(bed).locator(".count")).toHaveText("2");
});

test("nothing announces a share between the transcript and the composer", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  await expect(chip(bed)).toBeVisible();
  const inScreen = await chip(bed).evaluate((el) => !!el.closest(".screen"));
  expect(inScreen, "the chip lives over the transcript, not in the column above the composer").toBe(true);
});

test("Jump to latest clears the chip", async ({ bed }) => {
  bed.mock.setTranscript(imp, Array.from({ length: 80 }, (_, i) => ({ id: `r${i}`, kind: "reply" as const, text: `Reply number ${i}.` })));
  await bed.openSeat(SEATS.imp);
  await pickView(bed.page, "Verbose");
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  await expect(chip(bed)).toBeVisible();
  const feed = bed.page.locator(".transcript");
  await expect(feed).toContainText("Reply number 79.");
  // Scrolled up by script, since mobile WebKit has no wheel.
  await feed.evaluate((el) => {
    const box = [el, ...el.querySelectorAll("*")].find((n) => n.scrollHeight > n.clientHeight + 40 && getComputedStyle(n).overflowY !== "visible");
    box?.scrollTo(0, 0);
    box?.dispatchEvent(new Event("scroll"));
  });
  const jump = bed.page.getByRole("button", { name: /Jump to latest/ });
  await expect(jump).toBeVisible();
  const a = (await jump.boundingBox())!;
  const b = (await chip(bed).boundingBox())!;
  const overlap = !(a.x + a.width <= b.x || b.x + b.width <= a.x || a.y + a.height <= b.y || b.y + b.height <= a.y);
  expect(overlap, "Jump to latest and the chip do not cover each other").toBe(false);
});

test("a tap opens the Files tab on the newest file, beside the seat or as the sheet", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  bed.mock.shareMedia(imp, { name: "frame2.png", mime: "image/png", kind: "image", bytes: png });
  await chip(bed).click();
  // Five tabs can fold into one menu (COI-3865), so the panel says which view it shows.
  await expect(bed.page.locator("#side-panel"), "a tap opens the Files tab").toHaveAttribute("data-tab", "files");
  const docked = bed.page.getByRole("region", { name: "Files Imp-Dragonfly shared" });
  await expect(docked.getByRole("img", { name: "frame2.png" }), "the newest").toBeVisible();
  await expect(docked).toContainText("2 of 2");
  await expect(bed.page.getByRole("dialog", { name: "Shared by Imp-Dragonfly" }), "not the full-screen viewer").toHaveCount(0);
  await expect(chip(bed), "seen, so nothing is new").not.toHaveAccessibleName(/new/);
  await bed.step("files-tab", { compare: false });
});
