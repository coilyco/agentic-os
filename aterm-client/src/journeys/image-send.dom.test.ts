// COI-3496: the words can reach a busy seat before its attachment forms.
// So the words name the path, and the seat can open the file either way.
import { afterEach, expect, it } from "vitest";
import { claudeSession } from "../../testbed/scenes.ts";
import { attachImage, composer, PIXEL, pressSend, screen, SEATS, startBed, typeInto, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const PASTE = /^\x1b\[200~(.*)\x1b\[201~$/s;
const inner = (frame: string) => PASTE.exec(frame)?.[1] ?? null;

it.each([false, true])("gives a seat the words with the image's path in them, even if its attachment never forms (busy: %s)", async (working) => {
  bed = await startBed({ images: true });
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, claudeSession({ working }));
  await attachImage("shot.png");
  await until(() => screen.queryByRole("button", { name: "Remove image 1" }), "the chip");
  typeInto(composer(), "found some missing icons");
  await pressSend();

  await until(() => bed.mock.typed(SEATS.imp.id).at(-1) === "\r", "the send to finish");
  expect(bed.mock.uploads, "the host took one picture").toHaveLength(1);
  expect(bed.mock.uploads[0]!.bytes.equals(Buffer.from(PIXEL)), "the host took the picture's own bytes").toBe(true);

  const frames = bed.mock.typed(SEATS.imp.id);
  const path = inner(frames[0]!);
  expect(path, "the first paste is the lone path, which is what attaches").toMatch(/^\/tmp\/aterm\/images\/.+\.png$/);
  // A late attachment is as if the lone paste never came. The rest names the file.
  const rest = frames.slice(1).map((frame) => inner(frame) ?? frame);
  expect(rest, "the words are one paste that names the path and then says what the person wrote").toContain(`[Attached image: ${path}] found some missing icons`);
  expect(frames.at(-1)).toBe("\r");
});
