// files a seat shares open in a viewer over the seat, as a sequence, with a
// fallback for what the client cannot show. The host's `media` frames are scripted here.
// Decoded size, where things sit, 44px targets and a real video's metadata are the
// engine's, and so are not here. Chunked reads are checked through the Download button.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, openCard, pause, screen, SEATS, startBed, type Bed, type Device, until, within } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  delete (window as unknown as { __TAURI__?: object }).__TAURI__;
});

const imp = SEATS.imp.id;
const file = (name: string) => readFileSync(`${import.meta.dirname}/../testing/fixtures/media/${name}`);
const frame = (index: 1 | 2 | 3) => ({ name: index === 1 ? "frame1.png" : `frame${index}.jpg`, mime: index === 1 ? "image/png" : "image/jpeg", kind: "image" as const, bytes: file(index === 1 ? "frame1.png" : `frame${index}.jpg`) });

const chip = () => screen.queryByRole("button", { name: /shared \d+ files?/ });
const viewer = () => screen.queryByRole("dialog", { name: "Shared by Imp-Dragonfly" });
const docked = () => screen.queryByRole("region", { name: "Files Imp-Dragonfly shared" });
const inViewer = () => within(viewer()!);
const button = (name: string) => inViewer().getByRole("button", { name });
const says = (words: string) => until(() => viewer()?.textContent?.includes(words), `"${words}" in the viewer`);

async function start(device: Device = "desktop", options: Parameters<typeof startBed>[0] = {}): Promise<void> {
  bed = await startBed({ device, media: true, ...options });
  await bed.openSeat(SEATS.imp);
}

/** The chip opens the Files tab (COI-3896), and Pop out there opens the full viewer. */
async function openViewer(): Promise<void> {
  fireEvent.click(await until(chip, "the chip"));
  const files = await until(docked, "the Files tab");
  fireEvent.click(await until(() => within(files).queryByRole("button", { name: /^Pop out / }), "Pop out"));
  await until(viewer, "the viewer");
}

it("has no chip for a seat that shared nothing", async () => {
  await start();
  await pause(300);
  expect(chip()).toBeNull();
});

it("says a shared image so, opens it in a viewer, and spends the chip once it has been seen", async () => {
  await start();
  bed.mock.shareMedia(imp, frame(1));
  const first = await until(chip, "the chip");
  expect(first.getAttribute("aria-label") ?? first.textContent).toMatch(/^Imp-Dragonfly shared 1 file, 1 new/);
  fireEvent.click(first);
  await until(() => document.querySelector("#side-panel")?.getAttribute("data-tab") === "files", "the Files tab");
  const files = await until(docked, "the Files tab content");
  await until(() => within(files).queryByRole("img", { name: "frame1.png" }), "the picture");
  fireEvent.click(within(files).getByRole("button", { name: /^Pop out / }));
  await until(viewer, "the viewer");
  await until(() => inViewer().queryByRole("img", { name: "frame1.png" }), "the picture in the viewer");
  expect(viewer()!.textContent).toContain("Image, 3 KB");
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  await until(() => !viewer(), "the viewer to close");
  await until(() => !/new/.test(chip()?.getAttribute("aria-label") ?? ""), "the chip to be spent");
});

it("reads several frames as a sequence, and follows the newest until the person steps back", async () => {
  await start();
  for (const index of [1, 2, 3] as const) bed.mock.shareMedia(imp, frame(index));
  await until(() => /shared 3 files, 3 new/.test(chip()?.getAttribute("aria-label") ?? ""), "three new files");
  await openViewer();
  await says("3 of 3");
  expect((button("Next file") as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(button("Previous file"));
  await says("2 of 3");
  await until(() => inViewer().queryByRole("img", { name: "frame2.jpg" }), "frame 2");
  bed.mock.shareMedia(imp, frame(1));
  await says("2 of 4");
  fireEvent.click(button("Next file"));
  fireEvent.click(button("Next file"));
  await says("4 of 4");
  bed.mock.shareMedia(imp, frame(2));
  await says("5 of 5");
});

it("turns a frame that came out upside down in quarters", async () => {
  await start();
  bed.mock.shareMedia(imp, frame(1));
  await openViewer();
  const image = await until(() => inViewer().queryByRole("img", { name: "frame1.png" }), "the picture");
  fireEvent.click(button("Rotate"));
  await until(() => (image as HTMLElement).style.getPropertyValue("--turn") === "90deg", "a quarter turn");
  fireEvent.click(button("Rotate"));
  await until(() => (image as HTMLElement).style.getPropertyValue("--turn") === "180deg", "a half turn");
});

it("plays a video from its own controls, with no rotate", async () => {
  await start();
  bed.mock.shareMedia(imp, { name: "clip.webm", mime: "video/webm", kind: "video", bytes: file("clip.webm") });
  await openViewer();
  const video = await until(() => viewer()?.querySelector("video"), "the video");
  expect(video.hasAttribute("controls")).toBe(true);
  expect(inViewer().queryByRole("button", { name: "Rotate" }), "a rotate for a video").toBeNull();
});

it("gives a file it cannot show a card and a Download, read in chunks", async () => {
  await start();
  bed.mock.shareMedia(imp, { name: "print-log.gcode", mime: "text/plain", kind: "file", bytes: Buffer.alloc(4_500_000, 7) });
  await openViewer();
  await says("Treehouse cannot show this kind of file.");
  await says("File, 4.5 MB");
  expect(bed.mock.mediaReads, "something was read before it was asked for").toEqual([]);
  fireEvent.click(button("Download"));
  await until(() => bed.mock.mediaReads.length === 3, "three chunks", 10_000);
  expect(bed.mock.mediaReads.map((read) => read.offset), "read in 2 MB chunks").toEqual([0, 2_000_000, 4_000_000]);
  await says("Asked this device to save print-log.gcode");
});

it("says in words that the host no longer has a file, and offers to ask again", async () => {
  await start();
  bed.mock.shareMedia(imp, { ...frame(1), unreadable: true });
  await openViewer();
  await until(() => inViewer().queryByRole("alert")?.textContent?.includes("The host no longer has that file."), "the alert");
  expect(inViewer().getByRole("button", { name: "Try again" })).toBeTruthy();
});

it("works by keyboard: arrows step, and Escape closes", async () => {
  await start();
  bed.mock.shareMedia(imp, frame(1));
  bed.mock.shareMedia(imp, frame(2));
  await openViewer();
  await says("2 of 2");
  fireEvent.keyDown(viewer()!, { key: "ArrowLeft" });
  await says("1 of 2");
  fireEvent.keyDown(viewer()!, { key: "Escape" });
  await until(() => !viewer(), "the viewer to close");
});

it("says an app without the save plugin cannot save, and offers no Download", async () => {
  await start("desktop");
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = { core: { invoke: async () => undefined } };
  bed.mock.shareMedia(imp, { name: "print-log.gcode", mime: "text/plain", kind: "file", bytes: Buffer.from("G28\n") });
  await openViewer();
  await says("This app cannot save files yet. Open Treehouse in a browser on this device to download it.");
  expect(inViewer().queryByRole("button", { name: "Download" }), "a button that does nothing").toBeNull();
  expect(viewer()!.textContent).not.toContain("Download it to open it elsewhere.");
});

/** The app's bridge with the savefile plugin. It can refuse the Nth write. */
function appWithSave(refuse = 0): { commands: string[]; bytes: number; name: string } {
  const saves = { commands: [] as string[], bytes: 0, name: "" };
  let writes = 0;
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: {
      invoke: async (command: string, args?: { name?: string; data?: string }) => {
        if (!command.startsWith("plugin:savefile|")) return null;
        const verb = command.replace("plugin:savefile|", "");
        saves.commands.push(verb);
        if (verb === "available") return { place: "your Downloads folder" };
        if (verb === "begin") return ((saves.name = args?.name ?? ""), { id: "1", name: "print-log (1).gcode" });
        if (verb === "write") {
          if (++writes === refuse) throw { code: "unwritable", message: "No space left on device" };
          saves.bytes += atob(args?.data ?? "").length;
          return null;
        }
        if (verb === "finish") return { name: "print-log (1).gcode", place: "your Downloads folder" };
        return null;
      },
    },
  };
  return saves;
}

it("writes a file to Downloads in pieces inside the app with the save plugin, and says where", async () => {
  await start();
  const saves = appWithSave();
  bed.mock.shareMedia(imp, { name: "print-log.gcode", mime: "text/plain", kind: "file", bytes: Buffer.alloc(1_000_000, 7) });
  await openViewer();
  await says("Download it to open it elsewhere.");
  expect(viewer()!.textContent).not.toContain("cannot save files");
  fireEvent.click(button("Download"));
  await says("Saved print-log (1).gcode to your Downloads folder.");
  expect(saves.name).toBe("print-log.gcode");
  expect(saves.bytes, "every byte went over").toBe(1_000_000);
  expect(saves.commands.filter((c) => c !== "available")[0]).toBe("begin");
  expect(saves.commands).toContain("available");
  expect(saves.commands.at(-1)).toBe("finish");
});

it("says why the app could not write the file, and lets it be tried again", async () => {
  await start();
  const saves = appWithSave(1);
  bed.mock.shareMedia(imp, { name: "print-log.gcode", mime: "text/plain", kind: "file", bytes: Buffer.alloc(1_000_000, 7) });
  await openViewer();
  fireEvent.click(button("Download"));
  await says("print-log.gcode (1 MB) was not saved: No space left on device. Nothing was left in Downloads.");
  expect(saves.commands.at(-1), "what it opened was not cancelled").toBe("cancel");
  await until(() => !(button("Download") as HTMLButtonElement).disabled, "Download to be tried again");
});

// Where the seat said it shared: a phone opens on the transcript.
const step = (id: string, name: string, kind: string, size: number) => ({ id, kind: "tool", tool: { name: "mcp__treehouse__show_media", class: "mcp", summary: "Called treehouse.show_media", output: `${kind} ${JSON.stringify(name)}, ${size} bytes, shown to 2 clients`, ok: true } });
const transcript = () => document.querySelector<HTMLElement>(".transcript")!;

it("draws a shared image under its step on a phone, opens the Files tab on it, and says why a lost file is gone", async () => {
  await start("phone", { transcript: true });
  const banner = frame(1);
  bed.mock.shareMedia(imp, banner);
  bed.mock.setTranscript(imp, [
    { id: "p1", kind: "prompt", text: "Show me the banner and the pack." },
    step("t1", "pack.zip", "file", 4300000),
    step("t2", banner.name, "image", banner.bytes.length),
    { id: "r1", kind: "reply", text: "Both are shared.", complete: true },
  ]);
  await bed.openSeat(SEATS.imp);
  const picture = await until(() => within(transcript()).queryByRole("button", { name: /^Open frame1\.png/ }), "the picture where the seat shared it");
  expect(picture.querySelector("img")).toBeTruthy();
  await until(() => transcript().textContent?.includes("Shared pack.zip, which the host no longer has."), "the lost file's reason");
  fireEvent.click(picture);
  const files = await until(docked, "the Files tab");
  await until(() => within(files).queryByRole("img", { name: "frame1.png" }), "the picture in the tab");
  expect(viewer()).toBeNull();
});

it("makes a video a card on a phone that opens the Files tab on that item", async () => {
  await start("phone", { transcript: true });
  const clip = { name: "loop.mp4", mime: "video/mp4", kind: "video" as const, bytes: file("frame2.jpg") };
  bed.mock.shareMedia(imp, frame(1));
  bed.mock.shareMedia(imp, clip);
  bed.mock.shareMedia(imp, frame(3));
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "The clip?" }, step("t1", clip.name, "video", clip.bytes.length)]);
  await bed.openSeat(SEATS.imp);
  const card = await until(() => within(transcript()).queryByRole("button", { name: /loop\.mp4.*View/ }), "the card");
  fireEvent.click(card);
  await until(() => docked()?.textContent?.includes("2 of 3"), "the Files tab on the clip, not the newest");
});

it("opens a tapped file full screen on a phone while a question holds the sheet down", async () => {
  await start("phone", { transcript: true });
  const banner = frame(1);
  bed.mock.shareMedia(imp, banner);
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "Show me the banner." }, step("t2", banner.name, "image", banner.bytes.length)]);
  await bed.openSeat(SEATS.imp);
  const picture = await until(() => within(transcript()).queryByRole("button", { name: /^Open frame1\.png/ }), "the picture");
  bed.mock.push({ type: "ask", ask: { id: "q1", session: imp, header: "Pick", question: "Use this banner?", options: [{ label: "Yes", description: "" }, { label: "No", description: "" }], allow_other: false, multi: false } });
  await openCard();
  await until(() => screen.queryByText("Use this banner?"), "the question");
  fireEvent.click(picture);
  await until(viewer, "the viewer");
  await until(() => inViewer().queryByRole("img", { name: "frame1.png" }), "the picture in the viewer");
});

// every preview has a way out, and Escape closes it, not the seat.
it.each(["desktop", "phone"] as const)("closes the preview a tap opened, by its Close button and by Escape, on a %s", async (device) => {
  await start(device);
  bed.mock.shareMedia(imp, frame(1));
  const shut = () => until(() => !docked(), "the preview to close");
  fireEvent.click(await until(chip, "the chip"));
  const close = await until(() => docked() && within(docked()!).queryByRole("button", { name: "Close preview" }), "Close");
  await until(() => document.activeElement === close, "focus in the preview");
  fireEvent.click(close as HTMLElement);
  await shut();
  fireEvent.click(await until(chip, "the chip again"));
  await until(() => document.activeElement?.getAttribute("aria-label") === "Close preview", "focus in the preview again");
  fireEvent.keyDown(document.activeElement!, { key: "Escape" });
  await shut();
  expect(chip()).not.toBeNull();
});

it("closes the viewer on a tap around the file, and on Escape with focus dropped", async () => {
  await start();
  bed.mock.shareMedia(imp, frame(1));
  await openViewer();
  const image = await until(() => inViewer().queryByRole("img", { name: "frame1.png" }), "the picture");
  fireEvent.click(image);
  expect(viewer()).not.toBeNull();
  fireEvent.click(image.parentElement!);
  await until(() => !viewer(), "the tap to close it");
  fireEvent.click(within(docked()!).getByRole("button", { name: /^Pop out / }));
  await until(viewer, "the viewer again");
  fireEvent.keyDown(document.body, { key: "Escape" });
  await until(() => !viewer(), "Escape to close it");
});
