// COI-4928: the composer takes any file, by its button and by a drop, sends it in pieces,
// and says what became of it.
import { afterEach, expect, it } from "vitest";
import { fireEvent, pressSend, screen, SEATS, sentTo, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
});

/** 2.5 MB that differs along its length, so a lost or swapped piece shows. */
const BYTES = Uint8Array.from({ length: 2_500_000 }, (_, at) => at % 251);
const clip = () => new File([BYTES], "screen.mp4", { type: "video/mp4" });

async function open(options: Parameters<typeof startBed>[0] = { images: true, files: 100_000_000, compose: true }): Promise<HTMLInputElement> {
  bed = await startBed(options);
  await bed.openSeat(SEATS.imp);
  return until(() => document.querySelector<HTMLInputElement>('form.composer input[type="file"]'), "the file input");
}
function pick(picker: HTMLInputElement, file: File): void {
  Object.defineProperty(picker, "files", { value: [file], configurable: true });
  fireEvent.change(picker);
}
const composed = () => until(() => bed.mock.composes[0], "the compose frame", 10_000);
const said = () => document.querySelector("form.composer")?.textContent ?? "";

it("the attach button takes a video with no type filter, and the seat gets it byte for byte", async () => {
  const picker = await open();
  expect(picker.getAttribute("accept")).toBeNull();
  await screen.findByRole("button", { name: "Attach file" });
  pick(picker, clip());
  await screen.findByRole("button", { name: "Remove screen.mp4" });
  await pressSend();
  expect((await composed()).paths).toEqual([`/tmp/aterm/images/${SEATS.imp.id}-1/1-screen.mp4`]);
  expect(bed.mock.fileUploads[0]!.bytes.equals(Buffer.from(BYTES))).toBe(true);
});

it("a file dropped beside the message box attaches too", async () => {
  await open();
  fireEvent.drop(document.body, { dataTransfer: { types: ["Files"], files: [new File(["%PDF"], "plan.pdf", { type: "application/pdf" })] } });
  await screen.findByRole("button", { name: "Remove plan.pdf" });
});

it("a refused upload says why and keeps the file for another go", async () => {
  const picker = await open();
  pick(picker, clip());
  await screen.findByRole("button", { name: "Remove screen.mp4" });
  bed.mock.refuseUploads("disk_full");
  await pressSend();
  await until(() => said().includes("Not sent. The host's disk has no room for that file."), "the refusal in words");
  screen.getByRole("button", { name: "Remove screen.mp4" });
  expect(bed.mock.composes).toHaveLength(0);
  expect(sentTo(bed), "nothing reached the seat").toBe("");
});

it("Cancel stops an upload part way and sends nothing", async () => {
  const picker = await open();
  pick(picker, clip());
  await screen.findByRole("button", { name: "Remove screen.mp4" });
  await pressSend();
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));
  await until(() => said().includes("Upload cancelled."), "the cancel said");
  expect(bed.mock.composes).toHaveLength(0);
  screen.getByRole("button", { name: "Remove screen.mp4" });
});

it("a host without file upload keeps the picture button and refuses a video by name", async () => {
  const picker = await open({ images: true });
  await screen.findByRole("button", { name: "Add image" });
  pick(picker, clip());
  await until(() => said().includes("screen.mp4 was left out. This host takes PNG, JPEG, GIF and WebP pictures only"), "the refusal in words");
});

it("a drop on a read-only seat attaches nothing out of sight", async () => {
  bed = await startBed({ images: true, files: 100_000_000, lock: true });
  await bed.openSeat(SEATS.imp);
  await until(() => document.querySelector(".composer.locked"), "the locked box");
  const drop = fireEvent.drop(document.body, { dataTransfer: { types: ["Files"], files: [new File(["%PDF"], "plan.pdf", { type: "application/pdf" })] } });
  expect(drop, "the browser must not open the file over the app").toBe(false);
  expect(bed.mock.fileUploads).toHaveLength(0);
  expect(screen.queryByRole("button", { name: "Remove plan.pdf" })).toBeNull();
});
