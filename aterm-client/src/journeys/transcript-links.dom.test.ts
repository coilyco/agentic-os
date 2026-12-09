// COI-4095: a reply's link opens on a tap, and its text can be selected and kept. That
// nothing sits over the text, and what a double-click picks, need real hit testing.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const OAUTH = "https://example.com/oauth/authorize?client_id=abc123&state=xyz789";
const BARE = "https://example.com/docs/bare-link?x=1";
const LONG = `https://example.com/${"segment-".repeat(14)}end`;
const SPAN = "just aterm-client-gate";
const REPLY = [`Sign in here: [Notion sign-in](${OAUTH})`, "", `Or paste ${BARE} into a browser.`, "", `Run \`${SPAN}\` first.`, "", "```sh", "echo one", "```", "", `Long one: ${LONG}`].join("\n");

// A browser tab is what `window.open` gives, so the test records the calls instead.
async function open(device: "desktop" | "phone") {
  const seen: string[] = [];
  vi.spyOn(window, "open").mockImplementation((url?: string | URL) => (seen.push(String(url)), null));
  bed = await startBed({ device, transcript: true });
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "Sign me in" }, { id: "r1", kind: "reply", text: REPLY, complete: true }]);
  await bed.openSeat(SEATS.imp);
  // Default keeps an older reply on screen when a newer one arrives, as Focus does not.
  await bed.pickView("Default");
  await until(() => document.querySelectorAll(".transcript .turn a").length === 3, "three links");
  return seen;
}

it.each(["desktop", "phone"] as const)("a markdown link, a bare URL and a long URL each open on a click, on a %s", async (device) => {
  const seen = await open(device);
  for (const link of document.querySelectorAll(".transcript .turn a")) fireEvent.click(link);
  expect(seen, "each opened its whole address, in order").toEqual([OAUTH, BARE, LONG]);
});

it("a selection survives a new item arriving, and holds a code span's text", async () => {
  await open("desktop");
  const span = () => [...document.querySelectorAll(".transcript .turn p code")].find((each) => each.textContent === SPAN)!;
  const node = span();
  const range = document.createRange();
  range.selectNodeContents(node);
  getSelection()?.removeAllRanges();
  getSelection()?.addRange(range);
  expect(getSelection()?.toString()).toBe(SPAN);
  bed.mock.appendTranscript(imp, [{ id: "r2", kind: "reply", text: "More output arrives.", complete: true }]);
  await until(() => [...document.querySelectorAll(".transcript .turn")].find((each) => each.textContent?.includes("More output arrives.")), "the new reply", 8000);
  expect(getSelection()?.toString(), "the new reply did not clear it").toBe(SPAN);
  expect(span(), "the same node, not a redraw").toBe(node);
}, 15_000);
