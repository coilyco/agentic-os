// COI-3896: shared files are a small chip at the transcript's bottom right showing the
// newest file, not a full-width row above the composer. Where it sits is not checked.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const png = readFileSync("src/testing/fixtures/media/frame1.png");
const chip = () => screen.queryByRole("button", { name: /shared \d+ files?/ });
const start = async () => {
  bed = await startBed({ media: true, transcript: true });
  await bed.openSeat(SEATS.imp);
};

it("the chip shows the image itself, and its name counts the file and the new one", async () => {
  await start();
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  const found = await until(chip, "the chip");
  expect(found.getAttribute("aria-label") ?? found.textContent).toBe("Imp-Dragonfly shared 1 file, 1 new. Open in Files");
  await until(() => found.querySelector("img"), "the newest file's picture");
  // The chip lives over the transcript, not in the column above the composer.
  expect(found.closest(".screen")).not.toBeNull();
});

it("a zip shows a zip, and the count and new badge follow", async () => {
  await start();
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  bed.mock.shareMedia(imp, { name: "pack.zip", mime: "application/zip", kind: "file", bytes: Buffer.from("PK") });
  await until(() => /shared 2 files, 2 new/.test(chip()?.getAttribute("aria-label") ?? ""), "two files, two new");
  expect(chip()!.querySelector("img"), "the picture goes when the newest is not an image").toBeNull();
  expect(chip()!.querySelector(".new")?.textContent).toBe("2");
  expect(chip()!.querySelector(".count")?.textContent).toBe("2");
});

it("a tap opens the Files tab on the newest file, and nothing is new after", async () => {
  await start();
  bed.mock.shareMedia(imp, { name: "frame1.png", mime: "image/png", kind: "image", bytes: png });
  bed.mock.shareMedia(imp, { name: "frame2.png", mime: "image/png", kind: "image", bytes: png });
  fireEvent.click(await until(() => (/2 files/.test(chip()?.getAttribute("aria-label") ?? "") ? chip() : null), "two files"));
  await until(() => document.querySelector("#side-panel")?.getAttribute("data-tab") === "files", "the Files tab");
  const docked = await screen.findByRole("region", { name: "Files Imp-Dragonfly shared" });
  await until(() => docked.querySelector('img[alt="frame2.png"]'), "the newest file");
  expect(docked.textContent).toContain("2 of 2");
  expect(screen.queryByRole("dialog", { name: "Shared by Imp-Dragonfly" }), "not the full-screen viewer").toBeNull();
  expect(chip()?.getAttribute("aria-label") ?? "", "seen, so nothing is new").not.toMatch(/new/);
});
