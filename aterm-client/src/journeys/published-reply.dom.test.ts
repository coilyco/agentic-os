// a page another daemon published always shows a reply box under it. Where the attached
// machine can relay a reply (COI-5573), Send reaches the publishing seat, and where it
// cannot, the box stays with a reason and the draft (COI-5818).
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
});

const PAGE = `pg_${"b".repeat(20)}`;
const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const PAGES = "https://pages.testbed.invalid";
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
const entry = { page: PAGE, title: "Balance calls", files: 1, bytes: 1, created: "2026-12-27T00:00:00Z", updated: "2026-12-27T00:00:00Z" };

/** The accounts, broker and pages servers, played. */
function services(): void {
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const url = new URL(new Request(input, init).url);
    if (url.origin === ACCOUNTS) {
      if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
      if (url.pathname === "/v1/pages/token") return json(200, { token: "read-1", expires_in: 600, scope: "read" });
      return json(404, { error: "not_found", message: "not here" });
    }
    if (url.origin === BROKER) return json(200, { daemons: [] });
    if (url.origin === PAGES) {
      if (url.pathname === "/v1/pages") return json(200, { pages: [entry] });
      if (url.pathname === `/v1/pages/${PAGE}/view`) return json(200, { page: PAGE, url: `${PAGES}/s/1/sig/${PAGE}/index.html`, expires: 4_102_444_800 });
    }
    return shut(input, init);
  });
}

/** Signs in through the accounts hop, attaches a machine, then opens the page. */
async function openPublished(publishedReply: boolean, attach = true): Promise<HTMLElement> {
  services();
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_PAGES_URL", PAGES);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone", publishedReply });
  await bed.load();
  void (await import("../lib/app.svelte")).signInThroughBrowser();
  const hop = await until(() => Object.values(sessionStorage).flatMap((value) => (value.startsWith("{") ? [JSON.parse(value) as { state?: string }] : [])).find((each) => each.state), "the hop to keep its state");
  jsdom.reconfigure({ url: `${location.origin}/?code=code-1&state=${hop.state}` });
  await bed.reload();
  if (attach) {
    fireEvent.click(await bed.host());
    const { app } = await import("../lib/app.svelte");
    await until(() => app.link.state === "live", "the machine to be live");
  }
  const card = await screen.findByRole("region", { name: "New pages for you" });
  fireEvent.click(within(card).getByRole("button", { name: "Balance calls" }));
  return screen.findByRole("dialog", { name: "Balance calls" });
}

it("sends a reply to the seat that published the page, from a machine that can relay it", async () => {
  const reader = await openPublished(true);
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  // The welcome may land after the reader opens, and the box turns on then.
  await until(() => reader.textContent?.includes("Reply here."), "the box to turn on");
  await fireEvent.input(field, { target: { value: "ship it on Friday" } });
  fireEvent.click(within(reader).getByRole("button", { name: "Send" }));
  await until(() => reader.textContent?.includes("Sent to keen-beetle@ser8."), "the receipt naming the seat");
  expect(bed.mock.publishedReplies).toEqual([{ page: PAGE, body: "ship it on Friday" }]);
});

it("keeps the box and the draft, with the reason, where the machine cannot relay a reply", async () => {
  const reader = await openPublished(false);
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  expect(reader.textContent).toContain("This machine cannot pass a reply to the seat that published this page");
  await fireEvent.input(field, { target: { value: "still here" } });
  expect(within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "nothing can go from here").toBe(true);
  expect(field.value, "the draft stays").toBe("still here");
  expect(bed.mock.publishedReplies).toEqual([]);
});

it("keeps the box too, and says so, while no machine is connected", async () => {
  const reader = await openPublished(false, false);
  await within(reader).findByRole("textbox", { name: /^Reply to / });
  expect(reader.textContent).toContain("No machine is connected, so a reply cannot be sent");
  expect(within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled).toBe(true);
});
