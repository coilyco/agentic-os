// COI-3896: shared files are one small chip showing the newest file. COI-4789: it can be
// put away until the next file, and has its own row, so it covers no transcript text.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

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
  // It is in its own row above the composer, not floating over the transcript.
  expect(found.closest(".screen")).toBeNull();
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

const away = () => screen.queryByRole("button", { name: "Hide Imp-Dragonfly's files until the next one" });
const image = (name: string) => ({ name, mime: "image/png", kind: "image" as const, bytes: png });

it("the x puts the chip away without deleting a file, and the next file brings it back", async () => {
  await start();
  bed.mock.shareMedia(imp, image("frame1.png"));
  fireEvent.click(await until(away, "the x"));
  await until(() => !chip(), "the chip to leave");
  expect(screen.getByText("Hidden until the next file. The files stay in Files.")).toBeTruthy();
  const sidebar = await bed.sidebar();
  fireEvent.click(sidebar.querySelector<HTMLElement>("#side-switch")!);
  await until(() => screen.queryByRole("menuitemradio", { name: /^Files/ }), "the files, still reachable");
  bed.mock.shareMedia(imp, image("frame2.png"));
  await until(() => /shared 2 files/.test(chip()?.getAttribute("aria-label") ?? ""), "back, with both files");
});

it("Escape on the chip puts it away, stays on the seat, and lands in the message box", async () => {
  await start();
  bed.mock.shareMedia(imp, image("frame1.png"));
  const found = await until(chip, "the chip");
  found.focus();
  fireEvent.keyDown(found, { key: "Escape" });
  await until(() => !chip(), "the chip to leave");
  await until(() => document.activeElement?.id === "composer-input", "focus in the message box");
});

it("stays away after the app is reopened", async () => {
  await start();
  bed.mock.shareMedia(imp, image("frame1.png"));
  fireEvent.click(await until(away, "the x"));
  await bed.reload();
  await bed.openSeat(SEATS.imp);
  await pause(300);
  expect(chip()).toBeNull();
});
