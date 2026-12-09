// COI-3800: the person's own messages render as markdown, and an image they sent shows
// inline. The sending device draws its own copy at once, another reads the host's.
import { afterEach, expect, it } from "vitest";
import { attachImage, composer, PIXEL, fireEvent, pressSend, screen, SEATS, startBed, typeInto, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const reply = { id: "r0", kind: "reply", text: "Ready.", complete: true, at: "2026-11-27T21:00:00Z" };
const mine = (row: string) => document.querySelector<HTMLElement>(`.transcript .turn.me[data-row="${row}"]`);

async function openFocus(items: unknown[], hosted?: string): Promise<void> {
  bed = await startBed({ transcript: true, images: true, thumbs: true });
  if (hosted) bed.mock.hostImage(hosted, Buffer.from(PIXEL));
  bed.mock.setTranscript(imp, [reply, ...items]);
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Focus");
  await until(() => document.querySelector(".transcript")?.textContent?.includes("Ready."), "the transcript");
}

it("renders a sent message with code, a list and a link formatted", async () => {
  const words = "Check `aterm --list` first:\n\n- the **stripe**\n- the [runbook](https://example.com/runbook)";
  await openFocus([{ id: "p1", kind: "prompt", text: words, at: "2026-11-27T21:01:00Z" }]);
  const row = await until(() => mine("p1"), "the sent message");
  expect(row.querySelector("code")?.textContent).toBe("aterm --list");
  expect(row.querySelectorAll("ul > li")).toHaveLength(2);
  expect(row.querySelector("strong")?.textContent).toBe("stripe");
  expect(within(row).getByRole("link", { name: "runbook" })).toBeTruthy();
  expect(row.textContent, "the raw markdown is still there").not.toContain("`");
});

it("shows an image sent from this device at once, pending and settled, without asking the host", async () => {
  await openFocus([]);
  await attachImage("shot.png");
  typeInto(composer(), "this `icon` is wrong");
  await pressSend();

  const pending = () => document.querySelector<HTMLElement>('[data-row^="sending-"]');
  const row = await until(pending, "the pending copy");
  expect(within(row).getByRole("img", { name: "Image you sent" })).toBeTruthy();
  expect(row.querySelector("code")?.textContent).toBe("icon");

  const path = `/tmp/aterm/images/${imp}-1/upload-1.png`;
  bed.mock.appendTranscript(imp, [{ id: "p2", kind: "prompt", text: `[Image #1][Attached image: ${path}] this \`icon\` is wrong`, at: new Date().toISOString() }]);
  const settled = await until(() => mine("p2"), "the settled copy", 6000);
  await until(() => within(settled).queryByRole("img", { name: "Image you sent" }), "the image");
  await until(() => !pending(), "the pending copy to go");
  expect(settled.textContent, "the markers are not words").not.toContain("Attached image");
  expect(bed.mock.thumbReads, "this device drew its own copy").toHaveLength(0);
});

it("reads another device's image from the host, and a keypress opens it full size", async () => {
  const path = `/tmp/aterm/images/${imp}-1/upload-9.png`;
  await openFocus([{ id: "p3", kind: "prompt", text: `[Image #1][Attached image: ${path}] from the phone`, at: "2026-11-27T21:02:00Z" }], path);
  const row = await until(() => mine("p3"), "the sent message");
  await until(() => within(row).queryByRole("img", { name: "Image you sent" }), "the thumbnail");
  expect(bed.mock.thumbReads).toEqual([{ session: imp, path, full: false }]);

  const open = within(row).getByRole("button", { name: "Open image full size" });
  open.focus();
  fireEvent.click(open);
  const viewer = await screen.findByRole("dialog", { name: "Image you sent" });
  await within(viewer).findByRole("img");
  await until(() => bed.mock.thumbReads.at(-1)?.full === true, "the full-size read");
  fireEvent.keyDown(viewer, { key: "Escape" });
  await until(() => !screen.queryByRole("dialog", { name: "Image you sent" }), "the viewer to close");
  expect(document.activeElement, "focus goes back to the picture").toBe(open);
});

it("says in words that the host no longer holds an image", async () => {
  await openFocus([{ id: "p4", kind: "prompt", text: `[Attached image: /tmp/aterm/images/${imp}-1/upload-77.png] gone now`, at: "2026-11-27T21:03:00Z" }]);
  const row = await until(() => mine("p4"), "the sent message");
  await until(() => within(row).queryByRole("note"), "the note");
  expect(within(row).getByRole("note").textContent).toContain("no longer holds this image");
  expect(row.textContent).toContain("gone now");
});
