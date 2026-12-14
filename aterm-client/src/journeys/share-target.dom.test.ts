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

type Item = { name: string; mime: string; data: string };
/** Which cached copies the page let go of. */
const released: string[] = [];

/** The plugin as the page sees it: `take` once, then `read` in pieces and `release`. */
function plugin(answer: { files: Item[]; skipped: object[]; text: string | null }) {
  const held = new Map(answer.files.map((item, at) => [`share-${at}`, { ...item, bytes: Buffer.from(item.data, "base64") }]));
  let spent = false;
  return async (command: string, args?: Record<string, unknown>) => {
    if (command === "plugin:sharetarget|take") {
      if (spent) return { files: [], skipped: [], text: null };
      spent = true;
      return { ...answer, files: [...held].map(([id, item]) => ({ id, name: item.name, mime: item.mime, size: item.bytes.length })) };
    }
    if (command === "plugin:sharetarget|read") {
      const bytes = held.get(String(args!.id))!.bytes.subarray(Number(args!.offset), Number(args!.offset) + Number(args!.length));
      return { data: bytes.toString("base64") };
    }
    if (command === "plugin:sharetarget|release") return void released.push(...(args!.ids as string[]));
    throw new Error(`no ${command}`);
  };
}

/** The app as a share starts it: last host kept, no seat open, `take` answers once. */
async function shared(answer: { files: Item[]; skipped: object[]; text: string | null }, options: Parameters<typeof startBed>[0] = { images: true }): Promise<HTMLElement> {
  bed = await startBed(options);
  localStorage.setItem("aterm.last-open.v1", JSON.stringify({ host: "local" }));
  (window as unknown as { __TAURI__: object }).__TAURI__ = { core: { invoke: plugin(answer) } };
  await bed.load();
  return until(sheet, "the Send to a seat sheet");
}

/** The sheet leaves the seat to the person, so the journeys that send pick Imp first. */
const pickImp = async (open: HTMLElement) => fireEvent.click(await until(() => within(open).queryByRole("radio", { name: new RegExp(SEATS.imp.name) }), "Imp in the sheet"));
const sendTo = (open: HTMLElement, name: string) => until(() => within(open).queryByRole("button", { name }), `the ${name} button`);

it("an image-only host names each file it cannot take, and keeps Send off until they go", async () => {
  const open = await shared({
    files: [png, { name: "photo.heic", mime: "image/heic", data: "AAAA" }],
    skipped: [{ name: "huge.mov", reason: "too_big" }],
    text: "this broke after the update",
  });
  await until(() => within(open).queryByText(/huge\.mov is over 1000 MB/), "what the phone left out, named");
  expect((within(open).getByLabelText("Words to go with it, if any") as HTMLTextAreaElement).value).toBe("this broke after the update");
  await pickImp(open);
  await until(() => within(open).queryByText(/photo\.heic was left out\. This host takes PNG, JPEG, GIF and WebP pictures only/), "the HEIC refused by name");
  const send = await sendTo(open, `Send to ${SEATS.imp.name}`);
  expect((send as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(within(open).getByRole("button", { name: "Remove photo.heic" }));
  await until(() => !(send as HTMLButtonElement).disabled, "Send to be offered once it is gone");
  fireEvent.click(send);
  await until(() => !sheet(), "the sheet to go");
  expect(bed.mock.uploads).toHaveLength(1);
  expect(Buffer.from(bed.mock.uploads[0]!.bytes).equals(Buffer.from(PIXEL)), "the host received the picture's own bytes").toBe(true);
  await until(() => bed.mock.typed(SEATS.imp.id).join("").includes("this broke after the update"), "the words to reach the seat");
  // The words' own paste names the file, so a late attachment loses nothing (COI-3496).
  const words = bed.mock.typed(SEATS.imp.id).find((frame) => frame.includes("this broke after the update"));
  expect(words).toMatch(/\[Attached image: \/tmp\/aterm\/images\/[^\]]+\] this broke after the update/);
});

/** 2.5 MB that differs along its length, so a lost or swapped piece shows. */
const video = { name: "screen 1.mp4", mime: "video/mp4", data: Buffer.from(Uint8Array.from({ length: 2_500_000 }, (_, at) => at % 251)).toString("base64") };

it("a shared video goes up in pieces, arrives byte for byte, and the seat gets its path", async () => {
  released.length = 0;
  const open = await shared({ files: [video], skipped: [], text: null }, { images: true, files: 100_000_000, compose: true });
  await until(() => within(open).queryByText("screen 1.mp4"), "the video named");
  await pickImp(open);
  fireEvent.click(await sendTo(open, `Send to ${SEATS.imp.name}`));
  await until(() => !sheet(), "the sheet to go", 10_000);
  expect(bed.mock.fileUploads).toHaveLength(1);
  expect(bed.mock.fileUploads[0]!.bytes.equals(Buffer.from(video.data, "base64"))).toBe(true);
  expect(bed.mock.uploads, "nothing went by the picture route").toHaveLength(0);
  await until(() => bed.mock.composes.length === 1, "the compose frame");
  expect(bed.mock.composes[0]!.paths).toEqual([`/tmp/aterm/images/${SEATS.imp.id}-1/1-screen-1.mp4`]);
  expect(released, "the phone's cached copy is let go").toEqual(["share-0"]);
});

it("a video over the host's limit says the size and the limit, and nothing is sent", async () => {
  const open = await shared({ files: [video], skipped: [], text: null }, { images: true, files: 1_000_000 });
  await pickImp(open);
  await until(() => within(open).queryByText("screen 1.mp4 is 2.5 MB, over the 1 MB this host takes."), "the cap stated");
  expect((await sendTo(open, `Send to ${SEATS.imp.name}`) as HTMLButtonElement).disabled).toBe(true);
  expect(bed.mock.fileUploads).toHaveLength(0);
});

it("lists seats from another host, and sends there once that one is chosen", async () => {
  released.length = 0;
  bed = await startBed({ files: 100_000_000, compose: true });
  const server = await bed.another({ files: 100_000_000, compose: true, sessions: [{ name: "eng-platform-solo-ox", role: "eng-platform", identity: "Solo-Ox", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle" }] });
  localStorage.setItem("aterm.hosts.v1", JSON.stringify([{ label: "server", address: server.address }]));
  localStorage.setItem("aterm.last-open.v1", JSON.stringify({ host: "local" }));
  (window as unknown as { __TAURI__: object }).__TAURI__ = { core: { invoke: plugin({ files: [{ name: "notes.pdf", mime: "application/pdf", data: btoa("%PDF") }], skipped: [], text: null }) } };
  await bed.load();
  const open = await until(sheet, "the sheet");
  const there = await until(() => within(open).queryByRole("radio", { name: /Solo-Ox.*server/ }), "the other host's seat, with its host named");
  fireEvent.click(there);
  const send = await sendTo(open, "Send to Solo-Ox");
  await until(() => !(send as HTMLButtonElement).disabled, "the other host to connect");
  fireEvent.click(send);
  await until(() => !sheet(), "the sheet to go");
  expect(server.mock.fileUploads.map((file) => file.name)).toEqual(["notes.pdf"]);
  expect(bed.mock.fileUploads, "nothing landed on the first host").toHaveLength(0);
});

it("a refused upload says why, sends nothing, keeps the picture and words, and sends once allowed", async () => {
  const open = await shared({ files: [png], skipped: [], text: "keep these words" });
  await pickImp(open);
  const send = await sendTo(open, `Send to ${SEATS.imp.name}`);
  bed.mock.refuseUploads("too_large");
  fireEvent.click(send);
  const alert = await until(() => within(open).queryByRole("alert"), "the refusal");
  expect(alert.textContent).toContain("Not sent. The host took that as over 3 MB.");
  expect(alert.textContent).toContain("Your files and words stay here.");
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
  const open = await shared({ files: [png], skipped: [], text: null });
  await pickImp(open);
  await sendTo(open, `Send to ${SEATS.imp.name}`);
  fireEvent.click(within(open).getByRole("button", { name: "Discard" }));
  await until(() => !sheet(), "the sheet to go");
  expect(bed.mock.uploads).toHaveLength(0);
});

it("with no seat chosen Send says so and stays off, and a radio picks the seat", async () => {
  const open = await shared({ files: [png], skipped: [], text: null });
  const send = await sendTo(open, "Pick a seat");
  expect((send as HTMLButtonElement).disabled).toBe(true);
  const seat = await until(() => within(open).queryByRole("radio", { name: new RegExp(SEATS.beetle.name) }), "Beetle in the sheet");
  fireEvent.click(seat);
  await sendTo(open, `Send to ${SEATS.beetle.name}`);
  expect((seat as HTMLInputElement).checked).toBe(true);
});

it("a host that cannot take images says so and keeps Send off", async () => {
  const open = await shared({ files: [png], skipped: [], text: null }, {});
  await pickImp(open);
  const alert = await until(() => within(open).queryAllByRole("alert")[0], "the notice");
  expect(alert.textContent).toContain("This host cannot take attachments");
  expect((within(open).getByRole("button", { name: /^(Send to|Pick a seat)/ }) as HTMLButtonElement).disabled).toBe(true);
});

it("a launch with nothing shared opens no sheet", async () => {
  bed = await startBed({ images: true });
  (window as unknown as { __TAURI__: object }).__TAURI__ = { core: { invoke: async () => ({ files: [], skipped: [], text: null }) } };
  await bed.openSeat(SEATS.imp);
  expect(sheet()).toBeNull();
});

// COI-4415: the sheet sends as the composer does, so a link lost at Send is seen.
const sendingRow = () => document.querySelector<HTMLElement>('[data-row^="sending-"]');
const imp = SEATS.imp.id;

async function shareWords(words: string): Promise<HTMLElement> {
  const open = await shared({ files: [png], skipped: [], text: words }, { device: "phone", images: true, compose: true, transcript: true });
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
