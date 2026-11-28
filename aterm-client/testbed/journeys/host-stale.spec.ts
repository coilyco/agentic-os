// COI-3914: a host that stops answering the transcript shows a round hourglass over the
// search button, not a line by the composer. A tap says what and when, Retry reads again.
import { expect, kindOf, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { transcript: true, transcriptSearch: true } });
test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "landscape is its own journey"));

const imp = SEATS.imp.id;
const said = (n: number) => ({ id: `r${n}`, kind: "reply", text: `Reply number ${n}.`, complete: true });
const feed = (bed: Bed) => bed.page.locator(".transcript");
const hourglass = (bed: Bed) => bed.page.getByRole("button", { name: "Host not answering" });

test("the hourglass shows while the host is silent, says when it last answered, and Retry brings it back", async ({ bed }, info) => {
  // A desktop opens on the screen, so it is set to open on the transcript.
  if (kindOf(info) === "desktop") await bed.page.addInitScript(() => localStorage.setItem("aterm.seat-view-default.v1", "focus"));
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "Why is the stripe wrong?" }, said(1)]);
  await bed.openSeat(SEATS.imp);
  await expect(feed(bed)).toContainText("Reply number 1.");
  await expect(hourglass(bed), "no hourglass while the host answers").toHaveCount(0);

  // A reason the client does not know is a host that did not answer, not a refusal.
  bed.mock.refuseTranscript(imp, "host_down");
  await expect(hourglass(bed)).toBeVisible({ timeout: 10000 });
  await expect(feed(bed).getByRole("status").filter({ hasText: "Host not answering." })).toHaveCount(1);
  await expect(feed(bed), "the line by the composer is gone").not.toContainText("Not updating. The host did not answer.");
  const glass = (await hourglass(bed).boundingBox())!;
  expect(Math.min(glass.width, glass.height), "a 44px target").toBeGreaterThanOrEqual(44);
  const search = bed.page.getByRole("button", { name: "Search transcript" });
  if (await search.isVisible()) {
    const box = (await search.boundingBox())!;
    expect(Math.abs(box.x - glass.x), "stacked in one column with search").toBeLessThanOrEqual(1);
    expect(glass.y + glass.height, "directly above search").toBeLessThanOrEqual(box.y);
    expect(box.y - (glass.y + glass.height), "directly above search").toBeLessThanOrEqual(16);
  }
  const composer = (await bed.page.locator("#composer-input").boundingBox())!;
  expect(glass.y + glass.height, "clear of the composer").toBeLessThan(composer.y - 40);

  await hourglass(bed).click();
  await expect(hourglass(bed)).toHaveAttribute("aria-expanded", "true");
  const note = bed.page.getByRole("group", { name: "Host not answering" });
  await expect(note).toContainText("Not updating. The host did not answer.");
  await expect(note).toContainText(/It last answered/);
  await bed.step("host-stale", { compare: false });

  // Retry while still silent keeps it, and once the host answers it goes.
  const before = bed.mock.transcriptCalls.length;
  await note.getByRole("button", { name: "Retry" }).click();
  await expect.poll(() => bed.mock.transcriptCalls.length, "Retry reads again").toBeGreaterThan(before);
  await expect(hourglass(bed)).toBeVisible();
  bed.mock.refuseTranscript(imp, null);
  bed.mock.appendTranscript(imp, [said(2)]);
  await note.getByRole("button", { name: "Retry" }).click();
  await expect(hourglass(bed)).toHaveCount(0);
  await expect(feed(bed)).toContainText("Reply number 2.");
});
