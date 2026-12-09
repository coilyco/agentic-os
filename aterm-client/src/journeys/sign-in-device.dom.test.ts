// COI-3803: Cloudflare's check never passes in a seat's streamed browser, so a sign-in
// page and a challenge page open in the device's own browser instead.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, openSideTab, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  delete (window as unknown as { __TAURI__?: unknown }).__TAURI__;
  vi.restoreAllMocks();
  await bed.stop();
});

const AUTHORIZE = "https://claude.ai/oauth/authorize?code=true&state=SECRET";
const CHECKED = "https://shop.example.com/cart";
const card = () => screen.queryByRole("region", { name: "A seat opened a page" });
const driven = () => bed.mock.browserCalls.filter((call) => call.type === "browser_control" || call.type === "browser_navigate");

/** The app's opener bridge, recording each address it was asked to open. */
function inApp(): string[] {
  const opened: string[] = [];
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: { invoke: async (command: string, args?: { url?: string }) => void (command === "plugin:opener|open_url" && opened.push(args?.url ?? "")) },
  };
  return opened;
}

it("a seat's sign-in page offers only the device's browser, in the app", async () => {
  bed = await startBed();
  const opened = inApp();
  await bed.openSeat(SEATS.griffin);
  bed.mock.push({ type: "open_url", session: SEATS.beetle.id, url: AUTHORIZE });
  const open = await until(card, "the page card");
  expect(open.textContent).toContain("claude.ai/oauth/authorize?…");
  expect(within(open).queryByRole("button", { name: /Show here/ }), "the seat's browser can never pass the check").toBeNull();
  fireEvent.click(within(open).getByRole("button", { name: /Open in browser/ }));
  await until(() => !card(), "the card to go");
  expect(opened).toEqual([AUTHORIZE]);
  expect(driven(), "the seat's streamed browser was left alone").toEqual([]);
});

it("a seat's sign-in page offers only a new tab, in a browser", async () => {
  bed = await startBed();
  const open = vi.spyOn(window, "open").mockReturnValue(null);
  await bed.openSeat(SEATS.griffin);
  bed.mock.push({ type: "open_url", session: SEATS.beetle.id, url: AUTHORIZE });
  const shown = await until(card, "the page card");
  expect(within(shown).queryByRole("button", { name: /Show here/ })).toBeNull();
  fireEvent.click(within(shown).getByRole("button", { name: /Open in browser/ }));
  await until(() => open.mock.calls.length > 0, "a tab to open");
  expect(String(open.mock.calls[0]![0])).toBe(AUTHORIZE);
  expect(driven()).toEqual([]);
});

it("a Cloudflare check in the pane shows one button that opens the page in the device's browser", async () => {
  bed = await startBed();
  const opened = inApp();
  await bed.openSeat(SEATS.beetle);
  await openSideTab(bed, "Browser");
  await until(() => bed.mock.browserCalls.some((call) => call.type === "browser_watch"), "the pane to watch");
  const check = () => screen.queryByRole("group", { name: "Cloudflare check" });
  expect(check(), "an ordinary page has no button").toBeNull();
  bed.mock.loadPage(SEATS.beetle.id, { url: CHECKED, title: "Just a moment...", cloudflareCheck: true });
  const shown = await until(check, "the Cloudflare check");
  expect(within(shown).getAllByRole("button")).toHaveLength(1);
  fireEvent.click(within(shown).getByRole("button", { name: "Open in your browser" }));
  await until(() => opened.length > 0, "the device's browser to be asked");
  expect(opened).toEqual([CHECKED]);
  expect(driven(), "the pane never clicks the check or takes control").toEqual([]);
  bed.mock.loadPage(SEATS.beetle.id, { url: CHECKED, title: "Cart" });
  await until(() => !check(), "the button to leave with the check");
});
