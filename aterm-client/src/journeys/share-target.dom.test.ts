// COI-3485: an image shared from Android's Share menu. The plugin is faked at
// `window.__TAURI__` and answers `take` once, like the real one.
import { afterEach, expect, it } from "vitest";
import { fireEvent, pause, PIXEL, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  delete (window as unknown as { __TAURI__?: unknown }).__TAURI__;
  await bed.stop();
});

const PIXEL_B64 = btoa(String.fromCharCode(...PIXEL));
const sheet = () => screen.queryByRole("dialog", { name: "Send to a seat" });
const png = { name: "Screenshot_1.png", mime: "image/png", data: PIXEL_B64 };

/** The app as a share starts it: last host kept, no seat open, `take` answers once. */
async function shared(answer: object, options: Parameters<typeof startBed>[0] = { images: true }): Promise<HTMLElement> {
  bed = await startBed(options);
  localStorage.setItem("aterm.last-open.v1", JSON.stringify({ host: "local" }));
  let spent = false;
  (window as unknown as { __TAURI__: object }).__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        if (command !== "plugin:sharetarget|take") throw new Error(`no ${command}`);
        if (spent) return { images: [], skipped: [], text: null };
        spent = true;
        return answer;
      },
    },
  };
  await bed.load();
  return until(sheet, "the Send to a seat sheet");
}

/** The sheet leaves the seat to the person, so the journeys that send pick Imp first. */
const pickImp = async (open: HTMLElement) => fireEvent.click(await until(() => within(open).queryByRole("radio", { name: new RegExp(SEATS.imp.name) }), "Imp in the sheet"));
const sendTo = (open: HTMLElement, name: string) => until(() => within(open).queryByRole("button", { name }), `the ${name} button`);

it("a share opens the sheet, names what was left out, and sends the picture and words to the seat", async () => {
  const open = await shared({
    images: [png, { name: "photo.heic", mime: "image/heic", data: "AAAA" }],
    skipped: [{ name: "clip.mp4", reason: "not_image" }],
    text: "this broke after the update",
  });
  // Only the PNG is a picture the seat reads, and each thing left out says so in words.
  await until(() => within(open).queryByRole("button", { name: "Remove image 1" }), "the PNG");
  await until(() => within(open).queryByText(/photo\.heic is not an image the seat can read/), "the HEIC named");
  await until(() => within(open).queryByText(/clip\.mp4 is not an image the seat can read/), "the video named");
  expect(within(open).queryByRole("button", { name: "Remove image 2" })).toBeNull();
  expect((within(open).getByLabelText("Words to go with it, if any") as HTMLTextAreaElement).value).toBe("this broke after the update");
  // No seat is on screen, so Send waits on a choice and then names it.
  await pickImp(open);
  const send = await sendTo(open, `Send to ${SEATS.imp.name}`);
  expect((send as HTMLButtonElement).disabled).toBe(false);
  fireEvent.click(send);
  await until(() => !sheet(), "the sheet to go");
  expect(bed.mock.uploads).toHaveLength(1);
  expect(Buffer.from(bed.mock.uploads[0]!.bytes).equals(Buffer.from(PIXEL)), "the host received the picture's own bytes").toBe(true);
  await until(() => bed.mock.typed(SEATS.imp.id).join("").includes("this broke after the update"), "the words to reach the seat");
  expect(bed.mock.typed(SEATS.imp.id).join("")).toContain("/tmp/aterm/images/");
  // The words' own paste names the file, so a late attachment loses nothing (COI-3496).
  const words = bed.mock.typed(SEATS.imp.id).find((frame) => frame.includes("this broke after the update"));
  expect(words).toMatch(/\[Attached image: \/tmp\/aterm\/images\/[^\]]+\] this broke after the update/);
});

it("a refused upload says why, sends nothing, keeps the picture and words, and sends once allowed", async () => {
  const open = await shared({ images: [png], skipped: [], text: "keep these words" });
  await pickImp(open);
  const send = await sendTo(open, `Send to ${SEATS.imp.name}`);
  bed.mock.refuseUploads("too_large");
  fireEvent.click(send);
  const alert = await until(() => within(open).queryByRole("alert"), "the refusal");
  expect(alert.textContent).toContain("Not sent. The host took that as over 3 MB.");
  expect(alert.textContent).toContain("Your screenshot and words stay here.");
  expect((within(open).getByLabelText("Words to go with it, if any") as HTMLTextAreaElement).value).toBe("keep these words");
  within(open).getByRole("button", { name: "Remove image 1" });
  expect(bed.mock.typed(SEATS.imp.id), "nothing reached the seat").toEqual([]);
  bed.mock.refuseUploads(null);
  await until(() => !(within(open).getByRole("button", { name: `Send to ${SEATS.imp.name}` }) as HTMLButtonElement).disabled, "Send to be offered again");
  fireEvent.click(within(open).getByRole("button", { name: `Send to ${SEATS.imp.name}` }));
  await until(() => !sheet(), "the sheet to go");
  expect(bed.mock.uploads).toHaveLength(1);
});

it("Discard drops the share and puts nothing into the seat", async () => {
  const open = await shared({ images: [png], skipped: [], text: null });
  await pickImp(open);
  await sendTo(open, `Send to ${SEATS.imp.name}`);
  fireEvent.click(within(open).getByRole("button", { name: "Discard" }));
  await until(() => !sheet(), "the sheet to go");
  expect(bed.mock.uploads).toHaveLength(0);
});

it("with no seat chosen Send says so and stays off, and a radio picks the seat", async () => {
  const open = await shared({ images: [png], skipped: [], text: null });
  const send = await sendTo(open, "Pick a seat");
  expect((send as HTMLButtonElement).disabled).toBe(true);
  const seat = await until(() => within(open).queryByRole("radio", { name: new RegExp(SEATS.beetle.name) }), "Beetle in the sheet");
  fireEvent.click(seat);
  await sendTo(open, `Send to ${SEATS.beetle.name}`);
  expect((seat as HTMLInputElement).checked).toBe(true);
});

it("a host that cannot take images says so and keeps Send off", async () => {
  const open = await shared({ images: [png], skipped: [], text: null }, {});
  const alert = await until(() => within(open).queryAllByRole("alert")[0], "the notice");
  expect(alert.textContent).toContain("This host cannot take images");
  expect((within(open).getByRole("button", { name: /^(Send to|Pick a seat)/ }) as HTMLButtonElement).disabled).toBe(true);
});

it("a launch with nothing shared opens no sheet", async () => {
  bed = await startBed({ images: true });
  (window as unknown as { __TAURI__: object }).__TAURI__ = { core: { invoke: async () => ({ images: [], skipped: [], text: null }) } };
  await bed.openSeat(SEATS.imp);
  expect(sheet()).toBeNull();
});

// COI-4415: the sheet sends as the composer does, so a link lost at Send is seen.
const sendingRow = () => document.querySelector<HTMLElement>('[data-row^="sending-"]');
const imp = SEATS.imp.id;

async function shareWords(words: string): Promise<HTMLElement> {
  const open = await shared({ images: [png], skipped: [], text: words }, { device: "phone", images: true, compose: true, transcript: true });
  bed.mock.setTranscript(imp, [{ id: "r1", kind: "reply", text: "Ready.", complete: true, at: "2026-12-09T18:00:00Z" }]);
  await pickImp(open);
  return open;
}
const press = async (open: HTMLElement) => fireEvent.click(await sendTo(open, `Send to ${SEATS.imp.name}`));

it("sends the picture and words as one compose frame, never a paste and a timed Enter", async () => {
  const open = await shareWords("look at this crash");
  await press(open);
  await until(() => bed.mock.composes.length === 1, "the compose frame");
  expect(bed.mock.composes[0]).toMatchObject({ session: imp, body: "look at this crash" });
  expect(bed.mock.composes[0]!.paths).toHaveLength(1);
  expect(bed.mock.heard, "nothing went as raw input").not.toContain("input");
});

it("a share the link lost says so in the transcript, and Retry types it once", async () => {
  const open = await shareWords("are you there");
  // The daemon reads the frame and types it, then the link dies before the receipt.
  bed.mock.withholdReceipts(true);
  const dialled = bed.mock.dialCount();
  await press(open);
  await until(() => bed.mock.composes.length === 1, "the daemon to take it");
  await until(() => sendingRow()?.dataset.state === "dropped", "the not confirmed state", 25_000);
  expect(sendingRow()?.textContent).toContain("Not confirmed");
  bed.mock.withholdReceipts(false);
  // A tap before the redial is refused (COI-4828), so wait for the new link.
  await until(() => bed.mock.dialCount() > dialled, "the redial", 25_000);
  await pause(500);
  const retry = await until(() => within(sendingRow()!).queryByRole<HTMLButtonElement>("button", { name: "Retry" })?.matches(":enabled") && within(sendingRow()!).getByRole("button", { name: "Retry" }), "a Retry button that takes a tap", 25_000);
  fireEvent.click(retry);
  await until(() => bed.mock.composeFrames.length === 2 && sendingRow()?.dataset.state === "pending", "the receipt for the retry", 25_000);
  expect(bed.mock.composeFrames[1], "the retry changed the send id").toBe(bed.mock.composeFrames[0]);
  expect(bed.mock.composes, "the daemon took it as new twice").toHaveLength(1);
}, 60_000);

it("a link that drops right after Send leaves it sent, once", async () => {
  const open = await shareWords("ship the stripe fix");
  await press(open);
  await until(() => bed.mock.composes.length === 1, "the daemon to take it");
  bed.mock.dropClients();
  await until(() => !sheet(), "the sheet to go");
  expect(bed.mock.composes).toHaveLength(1);
  expect(bed.mock.typed(imp).filter((frame) => frame.includes("ship the stripe fix"))).toHaveLength(1);
});
