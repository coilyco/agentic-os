// COI-4095: a reply's link opens on a tap, and its text can be selected and kept.
import type { Page } from "@playwright/test";
import { expect, kindOf, leaveSidebar, pickView, SEATS, test, type Bed } from "../harness.ts";

test.use({ mockOptions: { transcript: true } });

const imp = SEATS.imp.id;
const OAUTH = "https://example.com/oauth/authorize?client_id=abc123&state=xyz789";
const BARE = "https://example.com/docs/bare-link?x=1";
const LONG = `https://example.com/${"segment-".repeat(14)}end`;
const SPAN = "just aterm-client-gate";
const REPLY = [`Sign in here: [Notion sign-in](${OAUTH})`, "", `Or paste ${BARE} into a browser.`, "", `Run \`${SPAN}\` first.`, "", "```sh", "echo one", "```", "", `Long one: ${LONG}`].join("\n");

// A browser tab is what `window.open` gives, so the journey records the calls instead.
async function open(bed: Bed, info: import("@playwright/test").TestInfo) {
  await bed.page.addInitScript(() => {
    const seen: string[] = [];
    Object.assign(window, { __opened: seen });
    window.open = ((url?: string | URL) => (seen.push(String(url)), null)) as typeof window.open;
  });
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "Sign me in" }, { id: "r1", kind: "reply", text: REPLY, complete: true }]);
  await bed.openSeat(SEATS.imp);
  // Default keeps an older reply on screen when a newer one arrives, as Focus does not.
  await pickView(bed.page, "Default");
  await leaveSidebar(bed.page);
  await expect(bed.page.locator(".transcript .turn a")).toHaveCount(3);
  void info;
}

const opened = (page: Page) => page.evaluate(() => (window as unknown as { __opened: string[] }).__opened);

test("a markdown link, a bare URL and a long URL each open on a tap or click", async ({ bed }, info) => {
  test.skip(kindOf(info) === "landscape", "portrait sizes");
  await open(bed, info);
  const links = bed.page.locator(".transcript .turn a");
  for (const at of [0, 1, 2]) {
    await links.nth(at).scrollIntoViewIfNeeded();
    if (kindOf(info) === "phone") await links.nth(at).tap();
    else await links.nth(at).click();
  }
  expect(await opened(bed.page), "each opened its whole address, in order").toEqual([OAUTH, BARE, LONG]);
  await bed.step("links", { compare: false });
});

test("a link, a code span and a block are selectable, and nothing sits over them", async ({ bed }, info) => {
  test.skip(kindOf(info) === "landscape", "portrait sizes");
  await open(bed, info);
  const parts = [".transcript .turn a", ".transcript .turn p code", ".transcript .code code", ".transcript .turn:not(.me)"];
  for (const selector of parts) {
    const part = bed.page.locator(selector).first();
    await part.scrollIntoViewIfNeeded();
    const state = await part.evaluate((el) => {
      const box = el.getBoundingClientRect();
      const top = document.elementFromPoint(box.x + Math.min(box.width / 2, 30), box.y + Math.min(box.height / 2, 10));
      return { select: getComputedStyle(el).userSelect, covered: !(top === el || el.contains(top)) };
    });
    expect(state, selector).toEqual({ select: expect.not.stringMatching(/^none$/), covered: false });
  }
});

test("a selection survives a new item arriving, and holds a code span's text", async ({ bed }, info) => {
  test.skip(kindOf(info) === "landscape", "portrait sizes");
  await open(bed, info);
  const span = bed.page.locator(".transcript .turn p code", { hasText: SPAN });
  await span.scrollIntoViewIfNeeded();
  // Touch has no word-pick gesture here, so a range stands in for a mouse's double-click.
  await span.evaluate((el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    getSelection()?.removeAllRanges();
    getSelection()?.addRange(range);
  });
  const held = () => bed.page.evaluate(() => getSelection()?.toString());
  expect(await held()).toBe(SPAN);
  bed.mock.appendTranscript(imp, [{ id: "r2", kind: "reply", text: "More output arrives.", complete: true }]);
  await expect(bed.page.locator(".transcript .turn", { hasText: "More output arrives." })).toBeVisible();
  expect(await held(), "the new reply did not clear it").toBe(SPAN);
  await expect(span, "the same node, not a redraw").toBeAttached();
});

test("a double-click picks a word of a code span", async ({ bed }, info) => {
  test.skip(kindOf(info) !== "desktop", "a mouse");
  await open(bed, info);
  await bed.page.locator(".transcript .turn p code", { hasText: SPAN }).dblclick({ position: { x: 8, y: 8 } });
  expect(await bed.page.evaluate(() => getSelection()?.toString())).toBe("just");
});
