// COI-3967, COI-3810: the newest entry sits clear of the transcript's round buttons,
// and the media viewer's footer labels sit inside their buttons.
import { readFileSync } from "node:fs";
import { expect, kindOf, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { transcript: true, transcriptSearch: true, media: true } });
test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "portrait sizes"));

const imp = SEATS.imp.id;
const said = (n: number) => ({ id: `r${n}`, kind: "reply", text: `Reply number ${n}.`, complete: true });
const LINE = "just aterm-client-testbed --project=phone-320 --grep overlay-clear && echo the last words of this line";
const newest = { id: "last", kind: "reply", text: ["Run this:", "", "```sh", LINE, LINE, "```"].join("\n"), complete: true };
const frame = { name: "frame1.png", mime: "image/png", kind: "image" as const, bytes: readFileSync(new URL("../fixtures/media/frame1.png", import.meta.url)) };

const search = (bed: Bed) => bed.page.getByRole("button", { name: "Search transcript" });
const hourglass = (bed: Bed) => bed.page.getByRole("button", { name: "Host not answering" });

/** The round buttons on screen that reach over the newest entry's box, by name. */
async function covering(bed: Bed): Promise<string[]> {
  const entry = (await bed.page.locator('.transcript [data-row="last"]').boundingBox())!;
  const over: string[] = [];
  for (const [name, button] of [["search", search(bed)], ["hourglass", hourglass(bed)]] as const) {
    if (!(await button.isVisible())) continue;
    const box = (await button.boundingBox())!;
    if (box.x < entry.x + entry.width && box.x + box.width > entry.x && box.y < entry.y + entry.height && box.y + box.height > entry.y) over.push(name);
  }
  return over;
}

const clear = (bed: Bed, why: string) => expect.poll(() => covering(bed), why).toEqual([]);

test("the newest entry stays clear as the round buttons arrive and move", async ({ bed }, info) => {
  await bed.page.addInitScript((view) => localStorage.setItem("aterm.seat-view-default.v1", view), kindOf(info) === "desktop" ? "focus" : "default");
  bed.mock.setTranscript(imp, [...Array.from({ length: 30 }, (_, at) => said(at + 1)), newest]);
  await bed.openSeat(SEATS.imp);
  await expect(bed.page.locator('.transcript [data-row="last"] .code')).toBeInViewport();
  if (kindOf(info) === "phone") await expect(search(bed)).toBeVisible();
  await clear(bed, "on open");
  await bed.step("newest", { compare: false });

  // A file shared at the newest line lifts the buttons, so the line goes up too.
  bed.mock.shareMedia(imp, frame);
  await expect(bed.page.getByRole("button", { name: /shared 1 file/ })).toBeVisible();
  await clear(bed, "with a shared file's chip");
  await bed.step("with-file", { compare: false });

  bed.mock.refuseTranscript(imp, "host_down");
  await expect(hourglass(bed)).toBeVisible({ timeout: 10000 });
  await clear(bed, "with the host silent");
  const glass = (await hourglass(bed).boundingBox())!;
  if (await search(bed).isVisible()) {
    const box = (await search(bed).boundingBox())!;
    expect(glass.y + glass.height, "the hourglass sits above search, not on it").toBeLessThanOrEqual(box.y);
  }
  await bed.step("host-silent", { compare: false });
});
