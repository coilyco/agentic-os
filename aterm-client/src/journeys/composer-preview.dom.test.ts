// A pending image's middle opens it larger, its X still removes it (COI-4009).
// Where the X's hit area ends is layout, so only what each control does is checked here.
import { afterEach, expect, it } from "vitest";
import { attachImage, composer, fireEvent, screen, SEATS, startBed, typeInto, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const viewer = () => screen.queryByRole("dialog", { name: "Image waiting to send" });
const thumb = () => screen.queryByRole("button", { name: "Preview image 1" });

it("opens a pending image larger, closes it three ways, and keeps the draft", async () => {
  bed = await startBed({ images: true, device: "phone" });
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), "words that stay");
  await attachImage("shot.png");
  const open = await until(thumb, "the thumbnail");

  const kept = async (how: string) => {
    await until(() => !viewer(), `${how} to close the preview`);
    expect(screen.queryByRole("button", { name: "Remove image 1" }), `${how} keeps the image`).toBeTruthy();
    expect(composer().value, `${how} keeps the draft`).toBe("words that stay");
  };

  fireEvent.click(open);
  const dialog = await until(viewer, "the preview");
  await until(() => document.activeElement === within(dialog).getByRole("button", { name: "Close", exact: true }), "focus on Close");
  fireEvent.keyDown(dialog, { key: "Escape" });
  await kept("Escape");

  fireEvent.click(thumb()!);
  const stage = (await until(viewer, "the preview again")).querySelector<HTMLElement>(".stage")!;
  fireEvent.click(stage);
  await kept("a tap outside the image");

  // By keyboard, since Safari gives a clicked button no focus to come back to.
  thumb()!.focus();
  fireEvent.click(thumb()!);
  fireEvent.click(within(await until(viewer, "the preview a third time")).getByRole("button", { name: "Close", exact: true }));
  await kept("Close");
  await until(() => document.activeElement === thumb(), "focus to come back to the thumbnail");

  fireEvent.click(screen.getByRole("button", { name: "Remove image 1" }));
  await until(() => !thumb(), "the X to remove it");
});
