// COI-4116: the warnings a seat's harness printed for Kai (COI-4107) show on that seat,
// its sidebar row carries a badge, and Dismiss closes one through the daemon.
import { expect, kindOf, test, seatEntry } from "../harness.ts";

const MCP = "1 MCP server needs authentication · run /mcp";
const SIZE = "3 instruction files add up to 157.7k chars, over the 150.0k-char total limit";
const WARNED = { id: "eng-platform-warned-ox", name: "Warned-Ox" };

test("a seat's warnings show on it, its row carries a badge, and Dismiss closes one", async ({ bed }, info) => {
  const since = new Date(Date.now() - 60_000).toISOString();
  bed.mock.addSession({
    name: WARNED.id, role: "eng-platform", identity: WARNED.name, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0,
    scene: "claude-idle", notices: [{ text: MCP, since }, { text: SIZE, since }],
  });
  // openSeat takes the fixed seats, so this one opens as it does: the host, then the row.
  await bed.page.goto("/");
  await bed.page.getByRole("tab", { name: /this Mac/ }).click();
  await seatEntry(bed.page, WARNED.name).click();

  const warnings = bed.page.getByRole("region", { name: /Warnings from Warned-Ox/ });
  await expect(warnings.getByText(MCP)).toBeVisible();
  await expect(warnings.getByText(SIZE)).toBeVisible();
  const view = bed.page.viewportSize()!;
  const box = (await warnings.boundingBox())!;
  expect(box.x + box.width, "the warnings stay inside the screen").toBeLessThanOrEqual(view.width + 1);
  expect(await bed.page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "no sideways scroll").toBe(true);
  await bed.step("warnings");

  await warnings.getByRole("button", { name: `Dismiss warning: ${MCP}` }).click();
  await expect(warnings.getByText(MCP), "the roster push drops the dismissed one").toHaveCount(0);
  await expect(warnings.getByText(SIZE)).toBeVisible();
  expect(bed.mock.noticeDismissals).toEqual([{ session: WARNED.id, text: MCP }]);

  if (kindOf(info) !== "desktop") await bed.page.getByRole("button", { name: /Seats, starting a seat, hosts and settings/ }).click();
  const row = seatEntry(bed.page, WARNED.name);
  await expect(row, "the row says the count aloud").toHaveAttribute("aria-label", /1 warning from claude/);
  await expect(row.locator(".notice-badge")).toHaveText("⚠ 1");
  await bed.step("badge", { compare: false });
});
