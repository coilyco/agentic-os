// a seat puts the file it is asking about in front of Kai. Beside the seat it
// opens the Files tab on that file. On a phone the question keeps the sheet down, so the
// file sits above the question instead. The host's frames are scripted here.
// Where the picture ends against the question, and the screen's edge, are layout.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, openCard, pause, screen, SEATS, startBed, type Bed, type Device, until, within } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const file = (name: string) => readFileSync(`${import.meta.dirname}/../testing/fixtures/media/${name}`);
const frame = (index: 1 | 2 | 3) => ({ name: index === 1 ? "frame1.png" : `frame${index}.jpg`, mime: index === 1 ? "image/png" : "image/jpeg", kind: "image" as const, bytes: file(index === 1 ? "frame1.png" : `frame${index}.jpg`) });
const ask = (id: string) => ({
  type: "ask",
  ask: { id, session: imp, header: "Sticker", question: "Which frame goes on the sticker?", options: [{ label: "frame1.png", description: "" }, { label: "frame2.jpg", description: "" }], allow_other: false, multi: false },
});

const docked = () => screen.queryByRole("region", { name: "Files Imp-Dragonfly shared" });
const glance = () => screen.queryByRole("region", { name: "Imp-Dragonfly is asking about this" });
const panelTab = () => document.querySelector("#side-panel")?.getAttribute("data-tab");

async function start(device: Device): Promise<void> {
  bed = await startBed({ device, media: true });
  await bed.openSeat(SEATS.imp);
}

it("gives a seat that shared nothing no Files tab", async () => {
  await start("desktop");
  await pause(300);
  expect(screen.queryByRole("tab", { name: /^Files/ })).toBeNull();
  expect(docked()).toBeNull();
});

it.each(["desktop", "phone"] as const)("brings a focused share up beside the question it is asked with, on a %s", async (device) => {
  await start(device);
  bed.mock.shareMedia(imp, frame(1));
  bed.mock.shareMedia(imp, frame(2), { focus: true });
  bed.mock.shareMedia(imp, frame(3));
  bed.mock.push(ask("pick"));
  await openCard();
  await until(() => screen.queryByText("Which frame goes on the sticker?"), "the question");
  if (device === "phone") {
    const above = await until(glance, "the file above the question");
    await until(() => within(above).queryByRole("img", { name: "frame2.jpg" }), "the focused file");
    expect(within(above).getByRole("button", { name: "Pop out frame2.jpg" })).toBeTruthy();
  } else {
    await until(() => panelTab() === "files", "the Files view");
    const files = await until(docked, "the Files tab");
    await until(() => within(files).queryByRole("img", { name: "frame2.jpg" }), "the focused file, not the newest");
    expect(files.textContent).toContain("2 of 3");
  }
});

it.each(["desktop", "phone"] as const)("focuses a file shared earlier, and Pop out opens the viewer on it, on a %s", async (device) => {
  await start(device);
  const first = bed.mock.shareMedia(imp, frame(1));
  bed.mock.shareMedia(imp, frame(3));
  bed.mock.push({ type: "media_focus", session: imp, media_id: first });
  if (device === "desktop") await until(() => panelTab() === "files", "the Files view");
  const files = await until(docked, "the Files tab, up on the file");
  await until(() => within(files).queryByRole("img", { name: "frame1.png" }), "the file");
  fireEvent.click(within(files).getByRole("button", { name: "Pop out frame1.png" }));
  const viewer = await screen.findByRole("dialog", { name: "Shared by Imp-Dragonfly" });
  await until(() => within(viewer).queryByRole("img", { name: "frame1.png" }), "the picture in the viewer");
});

it("changes nothing for a focus on a file the host no longer holds", async () => {
  await start("desktop");
  bed.mock.push({ type: "media_focus", session: imp, media_id: "media-gone" });
  await pause(400);
  expect(docked()).toBeNull();
  expect(panelTab()).not.toBe("files");
});
