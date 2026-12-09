// COI-3582: images attached to an unsent message are chips again after a reopen.
import { afterEach, expect, it, vi } from "vitest";
import { attachImage, composer, fireEvent, pressSend, screen, SEATS, startBed, typeInto, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const chips = () => document.querySelectorAll("form.composer ul.chips li");
const chipCount = (count: number) => until(() => chips().length === count, `${count} chip(s)`);
// The IndexedDB write is async, so a test waits for it before it reloads.
const stored = () =>
  new Promise<number>((resolve) => {
    const open = indexedDB.open("aterm.draft-images.v1", 1);
    open.onupgradeneeded = () => open.result.createObjectStore("images", { keyPath: "key" });
    open.onsuccess = () => {
      const all = open.result.transaction("images").objectStore("images").getAll();
      all.onsuccess = () => resolve((all.result as { files: unknown[] }[]).reduce((sum, row) => sum + row.files.length, 0));
    };
  });

async function start(): Promise<void> {
  bed = await startBed({ images: true });
  await bed.openSeat(SEATS.imp);
}

it("makes an attached image a chip again after the page is reopened", async () => {
  await start();
  await attachImage("shot-one.png");
  await chipCount(1);
  await expect.poll(stored).toBe(1);
  await bed.reopenSeat(SEATS.imp);
  await chipCount(1);
  await until(() => screen.queryAllByRole("status").some((each) => each.textContent?.includes("from your draft came back")), "the notice");
});

it("does not bring back a removed or sent image", async () => {
  await start();
  await attachImage("shot-one.png");
  await chipCount(1);
  await attachImage("shot-two.png");
  await chipCount(2);
  await expect.poll(stored).toBe(2);
  await bed.reopenSeat(SEATS.imp);
  await chipCount(2);
  fireEvent.click(within(chips()[0] as HTMLElement).getByRole("button", { name: /^Remove image/ }));
  await expect.poll(stored).toBe(1);
  await bed.reopenSeat(SEATS.imp);
  await chipCount(1);
  typeInto(composer(), "with the picture");
  await pressSend();
  await chipCount(0);
  await expect.poll(stored).toBe(0);
  await bed.reopenSeat(SEATS.imp);
  expect(chips(), "a sent image is not a draft").toHaveLength(0);
});

it("keeps an image with its seat", async () => {
  await start();
  await attachImage("for-imp.png");
  await chipCount(1);
  await expect.poll(stored).toBe(1);
  await bed.switchSeat(SEATS.beetle);
  await until(() => document.querySelector(".session h1")?.textContent?.includes(SEATS.beetle.name), "the other seat");
  await chipCount(0);
  await bed.switchSeat(SEATS.imp);
  await until(() => document.querySelector(".session h1")?.textContent?.includes(SEATS.imp.name), "the first seat");
  await chipCount(1);
});

it("says the images are not kept when the device keeps no storage", async () => {
  vi.stubGlobal("indexedDB", undefined);
  bed = await startBed({ images: true });
  vi.stubGlobal("indexedDB", undefined);
  await bed.openSeat(SEATS.imp);
  await attachImage("shot-one.png");
  await chipCount(1);
  await until(() => screen.queryByText(/These images will not be kept if the page closes/), "the warning");
});
