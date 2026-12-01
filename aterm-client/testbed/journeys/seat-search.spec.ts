// COI-3797 slice 2: one search over every live seat, grouped by seat, and a tap opens
// that seat at the match.
import { expect, loadFonts, SEATS, test } from "../harness.ts";

test.use({ mockOptions: { transcript: true, transcriptSearch: true, transcriptSearchAll: true } });

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const filler = (seat: string, from: number, count: number) => Array.from({ length: count }, (_, at) => ({ id: `${seat}-${from + at}`, kind: "reply", text: `${seat} item ${from + at}.`, complete: true }));

test("results from two seats, grouped, and a tap opens the seat at its match", async ({ bed }) => {
  // Beetle said it early in a long transcript, Imp near its end, and Turtle never.
  bed.mock.setTranscript(SEATS.beetle.id, [...filler("beetle", 1, 4), { id: "beetle-early", kind: "prompt", text: "Move the lighthouse backups first.", at: ago(2 * 24 * 60) }, ...filler("beetle", 6, 600)]);
  bed.mock.setTranscript(SEATS.imp.id, [...filler("imp", 1, 40), { id: "imp-late", kind: "reply", text: "The lighthouse page is done.", complete: true, at: ago(5) }, ...filler("imp", 42, 3)]);
  bed.mock.setTranscript(SEATS.turtle.id, filler("turtle", 1, 20));
  await bed.page.addInitScript(() => localStorage.setItem("aterm.seat-view-default.v1", "default"));
  await bed.page.goto("/");
  await loadFonts(bed.page);
  await bed.page.getByRole("tab", { name: /this Mac/ }).click();

  const field = bed.page.getByRole("searchbox", { name: "Search every seat's transcript" });
  await field.fill("lighthouse");
  await expect(bed.page.locator(".seat-search [role=status]")).toHaveText("2 matches in 2 seats");
  const groups = bed.page.locator(".seat-search .seat");
  await expect(groups).toHaveCount(2);
  await expect(groups.filter({ hasText: SEATS.beetle.name })).toContainText("Move the lighthouse backups first.");
  await expect(groups.filter({ hasText: SEATS.imp.name })).toContainText("The lighthouse page is done.");
  await expect(groups.filter({ hasText: SEATS.turtle.name }), "a seat with no match has no group").toHaveCount(0);
  await expect(groups.filter({ hasText: SEATS.beetle.name }).locator(".hit time"), "when it was said").toHaveText("2d ago");
  await expect(groups.filter({ hasText: SEATS.imp.name }).locator(".hit time")).toHaveText("5m ago");
  await bed.step("two-seats");

  await groups.filter({ hasText: SEATS.beetle.name }).getByRole("button", { name: /lighthouse backups/ }).click();
  const row = bed.page.locator('.transcript [data-row="beetle-early"]');
  await expect(row, "the seat opens on the match, paged in from item 5 of 606").toBeInViewport();
  await expect(bed.page.getByRole("searchbox", { name: "Search this seat's transcript" })).toHaveValue("lighthouse");
  await expect(bed.page.locator(".transcript .search [role=status]")).toHaveText("1 of 1");
  await bed.step("opened-at-match");
});

test("the count sits under the field, which keeps its width, and a match with no time has no gap", async ({ bed }) => {
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "imp-late", kind: "reply", text: "The lighthouse page is done.", complete: true, at: ago(5) }]);
  // The host gave this match no time.
  bed.mock.setTranscript(SEATS.turtle.id, [{ id: "turtle-1", kind: "reply", text: "A lighthouse note, no time.", complete: true }]);
  await bed.page.addInitScript(() => localStorage.setItem("aterm.seat-view-default.v1", "default"));
  await bed.page.goto("/");
  await loadFonts(bed.page);
  await bed.page.getByRole("tab", { name: /this Mac/ }).click();

  const field = bed.page.getByRole("searchbox", { name: "Search every seat's transcript" });
  const status = bed.page.locator(".seat-search [role=status]");
  await expect(status, "no room taken before a search").toHaveText("");
  const before = (await field.boundingBox())!;
  await field.fill("lighthouse");
  await expect(status).toHaveText("2 matches in 2 seats");
  await expect(status, "announced as it changes").toHaveAttribute("aria-live", "polite");
  const [box, count] = [(await field.boundingBox())!, (await status.boundingBox())!];
  expect(count.y, "under the field, not beside it").toBeGreaterThanOrEqual(box.y + box.height);
  expect(box.width, "a count never squeezes the field").toBe(before.width);

  const imp = bed.page.locator(".seat-search .seat", { hasText: SEATS.imp.name });
  const turtle = bed.page.locator(".seat-search .seat", { hasText: SEATS.turtle.name });
  await expect(imp.locator(".hit time")).toHaveText("5m ago");
  await expect(turtle.locator(".hit time"), "no time, so no time element").toHaveCount(0);
  const [withTime, without] = [(await imp.locator(".hit .meta").boundingBox())!, (await turtle.locator(".hit .meta").boundingBox())!];
  expect(without.height, "no gap left where a time would be").toBeLessThan(withTime.height);
  await bed.step("count-and-times");
});
