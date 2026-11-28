// COI-3907: the blocks under the seat list share the cards' gutter, and the page clears
// the phone's bars. The insets are set as the Android app sets them.
import type { Page } from "@playwright/test";
import { expect, kindOf, loadFonts, test } from "../harness.ts";

test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "landscape is its own journey"));

const INSETS = { top: 40, bottom: 34 };

async function overview(page: Page, insets = INSETS): Promise<void> {
  await page.goto("/");
  await loadFonts(page);
  await page.evaluate(({ top, bottom }) => {
    document.documentElement.style.setProperty("--safe-top", `${top}px`);
    document.documentElement.style.setProperty("--safe-bottom", `${bottom}px`);
  }, insets);
  await page.getByRole("tab", { name: /this Mac/ }).click();
  await expect(page.getByRole("region", { name: "Seats", exact: true })).toBeVisible();
}

const left = (page: Page, selector: string) => page.locator(selector).first().evaluate((el) => el.getBoundingClientRect().left);

test("on a phone the feedback, Roles and Settings blocks line up with the cards and clear both bars", async ({ page }, info) => {
  test.skip(kindOf(info) !== "phone", "the blocks sit under the list only on a phone");
  await overview(page);
  const card = await left(page, ".overview .open");
  for (const [name, selector] of [["Send feedback", "#sidebar-menu .feedback .entry"], ["Roles", "#sidebar-menu > .link >> nth=0"], ["Settings", "#sidebar-menu > .link >> nth=-1"], ["host chip", "#sidebar-menu [role=tablist] .tab"]] as const) {
    expect(Math.abs((await page.locator(selector).first().evaluate((el) => el.getBoundingClientRect().left)) - card), `${name} is off the cards' gutter`).toBeLessThanOrEqual(1);
  }
  const width = page.viewportSize()!.width;
  const right = await page.locator("#sidebar-menu > .link").last().evaluate((el) => el.getBoundingClientRect().right);
  expect(right, "Settings runs past the right gutter").toBeLessThanOrEqual(width - card + 1);
  // The status bar does not draw over the top of the list.
  const top = await page.locator("section.overview").evaluate((el) => el.getBoundingClientRect().top);
  expect(top, "the list starts under the status bar").toBeGreaterThanOrEqual(INSETS.top);
  // Scrolled to the end, Settings sits above the gesture bar with room to spare.
  const settings = page.getByRole("button", { name: "Settings", exact: true }).last();
  await settings.evaluate((el) => {
    for (let node: Element | null = el; node; node = node.parentElement) node.scrollTop = node.scrollHeight;
  });
  const gap = await settings.evaluate((el) => {
    let end = innerHeight;
    for (let node = el.parentElement; node; node = node.parentElement) {
      const style = getComputedStyle(node);
      if (/(auto|scroll)/.test(style.overflowY) && node.scrollHeight > node.clientHeight) { end = Math.min(end, node.getBoundingClientRect().bottom); break; }
    }
    return end - el.getBoundingClientRect().bottom;
  });
  expect(gap, "Settings touches the bottom edge").toBeGreaterThanOrEqual(INSETS.bottom + 16);
  await page.screenshot({ path: info.outputPath("seats-foot.png") });
});

test("on a desktop the foot of the side list keeps the list's edge and clears the bottom", async ({ page }, info) => {
  test.skip(kindOf(info) !== "desktop", "the side list is a desktop's");
  await overview(page, { top: 0, bottom: 0 });
  const host = await left(page, ".sidebar [role=tablist] .tab");
  const feedback = await left(page, ".sidebar .feedback .entry");
  await page.locator(".sidebar").evaluate((el) => (el.scrollTop = el.scrollHeight));
  const settings = await page.locator(".sidebar > .link").last().boundingBox();
  const end = await page.locator(".sidebar").evaluate((el) => el.getBoundingClientRect().bottom);
  expect(Math.abs(feedback - host), "Send feedback is off the list's edge").toBeLessThanOrEqual(3);
  expect(Math.abs(settings!.x - host), "Settings is off the list's edge").toBeLessThanOrEqual(3);
  expect(end - (settings!.y + settings!.height), "Settings touches the bottom").toBeGreaterThanOrEqual(12);
  await page.screenshot({ path: info.outputPath("seats-foot-desktop.png") });
});
