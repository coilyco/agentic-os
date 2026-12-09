// COI-3520: the apps ignore window.open, so an artifact or link opens through their
// opener plugin, faked here at `window.__TAURI__`.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  delete (window as unknown as { __TAURI__?: unknown }).__TAURI__;
  vi.restoreAllMocks();
});

const ARTIFACT = "https://claude.ai/artifact/LfwfhS4hgtHYSAB5gXhKsj";
const SHORT = "claude.ai/artifact/LfwfhS4hgtHYSAB5gXhKsj";
const PAGE = "https://accounts.example.com/login";
const card = () => screen.queryByRole("region", { name: "A seat opened a page" });
const button = (name: RegExp) => (card() ? within(card()!).queryByRole("button", { name }) : null);
const driven = () => bed.mock.browserCalls.filter((call) => call.type === "browser_control" || call.type === "browser_navigate");

/** The app's bridge: records each opener call, and refuses while `refuse` is set. */
function inApp(): { opened: string[]; refuse: string } {
  const bridge = { opened: [] as string[], refuse: "" };
  (window as unknown as { __TAURI__: unknown }).__TAURI__ = {
    core: {
      invoke: async (command: string, args?: { url?: string }) => {
        if (command !== "plugin:opener|open_url") return null;
        if (bridge.refuse) throw { message: bridge.refuse };
        bridge.opened.push(args?.url ?? "");
        return null;
      },
    },
  };
  return bridge;
}

async function pushed(url: string, options: Parameters<typeof startBed>[0] = {}): Promise<void> {
  bed = await startBed(options);
  await bed.openSeat(SEATS.griffin);
  await until(() => bed.mock.browserCalls.some((call) => call.type === "subscribe" && call.channel === "open_url"), "the client to ask for pages");
  bed.mock.push({ type: "open_url", session: SEATS.beetle.id, url });
  await until(card, "the card");
}

it("opens an artifact card in the device's browser from the app, with no second step", async () => {
  const bridge = inApp();
  await pushed(ARTIFACT);
  expect(card()!.textContent).toContain(SHORT);
  expect(button(/Show here/), "the seat's own browser cannot show claude.ai").toBeNull();
  fireEvent.click(button(/Open in browser/)!);
  await until(() => !card(), "the card to go");
  expect(bridge.opened).toEqual([ARTIFACT]);
  expect(driven(), "the seat's streamed browser was left alone").toEqual([]);
  expect(screen.getByRole("heading", { name: SEATS.griffin.name, level: 1 }), "the seat on screen did not change").toBeTruthy();
});

it("keeps the card and says why when the app cannot open it, and works once it can", async () => {
  const bridge = inApp();
  await pushed(ARTIFACT);
  bridge.refuse = "no app can open this";
  fireEvent.click(button(/Open in browser/)!);
  const failed = () => screen.queryAllByRole("alert").find((each) => each.textContent?.includes("did not open in the browser: no app can open this"));
  await until(failed, "the reason");
  expect(card()!.textContent, "the address stays to copy").toContain(SHORT);
  bridge.refuse = "";
  fireEvent.click(button(/Open in browser/)!);
  await until(() => !card(), "the card to go");
  expect(failed(), "a success clears the reason").toBeUndefined();
  expect(bridge.opened).toEqual([ARTIFACT]);
});

it("still shows a plain page in the seat's browser from the app", async () => {
  const bridge = inApp();
  await pushed(PAGE);
  fireEvent.click(button(/Show here/)!);
  await expect.poll(driven).toEqual([
    { type: "browser_control", session: SEATS.beetle.id, take: true },
    { type: "browser_navigate", session: SEATS.beetle.id, url: PAGE },
  ]);
  expect(bridge.opened).toEqual([]);
});

it("offers only Show here in a browser tab", async () => {
  await pushed(ARTIFACT);
  expect(button(/Show here/)).toBeTruthy();
  expect(button(/Open in browser/)).toBeNull();
});

// COI-3559: a host with no browser left the phone out of open_url, so a seat's page
// opened on the host's screen and the phone showed nothing.
it("takes a seat's page in the Android app from a host that serves no browser", async () => {
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (Linux; Android 14; Pixel 7) AppleWebKit/537.36 Mobile Safari/537.36");
  const bridge = inApp();
  await pushed(PAGE, { device: "phone", noBrowser: true });
  expect(card()!.textContent).toContain("accounts.example.com");
  expect(button(/Show here/), "the host has no browser to show it in").toBeNull();
  fireEvent.click(button(/Open in browser/)!);
  await until(() => !card(), "the card to go");
  expect(bridge.opened).toEqual([PAGE]);
});
