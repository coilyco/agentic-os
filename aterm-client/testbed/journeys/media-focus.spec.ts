// COI-3895: a seat puts the file it is asking about in front of Kai. Beside the seat it
// opens the Files tab on that file. On a phone the question keeps the sheet down, so the
// file sits above the question instead. The host's frames are scripted here.
import { readFileSync } from "node:fs";
import { expect, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { media: true } });

const imp = SEATS.imp.id;
const file = (name: string) => readFileSync(new URL(`../fixtures/media/${name}`, import.meta.url));
const frame = (index: 1 | 2 | 3) => ({ name: index === 1 ? "frame1.png" : `frame${index}.jpg`, mime: index === 1 ? "image/png" : "image/jpeg", kind: "image" as const, bytes: file(index === 1 ? "frame1.png" : `frame${index}.jpg`) });
const ask = (id: string) => ({
  type: "ask",
  ask: { id, session: imp, header: "Sticker", question: "Which frame goes on the sticker?", options: [{ label: "frame1.png", description: "" }, { label: "frame2.jpg", description: "" }], allow_other: false, multi: false },
});

const phone = (bed: Bed) => (bed.page.viewportSize()?.width ?? 1440) <= 1000;
const filesTab = (bed: Bed) => bed.page.locator("#side-item-files, #side-switch:has-text(\"Files\")");
const docked = (bed: Bed) => bed.page.getByRole("region", { name: "Files Imp-Dragonfly shared" });
const glance = (bed: Bed) => bed.page.getByRole("region", { name: "Imp-Dragonfly is asking about this" });

test("a seat that shared nothing has no Files tab", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await expect(filesTab(bed)).toHaveCount(0);
});

test("a focused share comes up beside the question it is asked with", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.shareMedia(imp, frame(1));
  bed.mock.shareMedia(imp, frame(2), { focus: true });
  bed.mock.shareMedia(imp, frame(3));
  bed.mock.push(ask("pick"));
  const card = bed.page.getByText("Which frame goes on the sticker?");
  await expect(card).toBeVisible();
  if (phone(bed)) {
    await expect(glance(bed).getByRole("img", { name: "frame2.jpg" }), "the file sits above the question").toBeVisible();
    const picture = (await glance(bed).getByRole("img").boundingBox())!;
    const question = (await card.boundingBox())!;
    expect(picture.y + picture.height, "the picture ends above the question").toBeLessThanOrEqual(question.y + 1);
    await expect(glance(bed).getByRole("button", { name: "Pop out frame2.jpg" })).toBeVisible();
  } else {
    await expect(bed.page.locator("#side-panel"), "the Files view, as a tab or folded").toHaveAttribute("data-tab", "files");
    await expect(docked(bed).getByRole("img", { name: "frame2.jpg" }), "the focused file, not the newest").toBeVisible();
    await expect(docked(bed)).toContainText("2 of 3");
  }
  await bed.step("asking", { compare: false });
  const box = (await card.boundingBox())!;
  expect(box.x + box.width, "the question stays on screen").toBeLessThanOrEqual(bed.page.viewportSize()!.width + 1);
});

test("a seat can focus a file it shared earlier, and Pop out opens the viewer on it", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const first = bed.mock.shareMedia(imp, frame(1));
  bed.mock.shareMedia(imp, frame(3));
  bed.mock.push({ type: "media_focus", session: imp, media_id: first });
  if (phone(bed)) {
    await expect(docked(bed).getByRole("img", { name: "frame1.png" }), "no question, so the sheet rises on the file").toBeVisible();
  } else {
    await expect(bed.page.locator("#side-panel"), "the Files view, as a tab or folded").toHaveAttribute("data-tab", "files");
    await expect(docked(bed).getByRole("img", { name: "frame1.png" })).toBeVisible();
  }
  await bed.step("focused", { compare: false });
  await docked(bed).getByRole("button", { name: "Pop out frame1.png" }).click();
  const viewer = bed.page.getByRole("dialog", { name: "Shared by Imp-Dragonfly" });
  await expect(viewer.getByRole("img", { name: "frame1.png" })).toBeVisible();
});

test("a focus for a file the host no longer holds changes nothing", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  bed.mock.push({ type: "media_focus", session: imp, media_id: "media-gone" });
  await expect(filesTab(bed)).toHaveCount(0);
});
