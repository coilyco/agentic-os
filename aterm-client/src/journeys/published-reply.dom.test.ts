// a page another daemon published always shows a reply box under it. Where the attached
// machine can relay a reply (COI-5573), Send reaches the publishing seat, and where it
// cannot, the box stays with a reason and the draft (COI-5818). A reader with no machine
// attached takes one itself, so a link opened in a fresh tab can answer (COI-5818).
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed, type Mock } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
let other: Mock | null = null;
afterEach(async () => {
  await bed.stop();
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
  vi.doUnmock("../lib/build");
  Reflect.deleteProperty(navigator, "credentials");
});

const PAGE = `pg_${"b".repeat(20)}`;
const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const PAGES = "https://pages.testbed.invalid";
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
const entry = { page: PAGE, title: "Balance calls", files: 1, bytes: 1, created: "2026-12-27T00:00:00Z", updated: "2026-12-27T00:00:00Z" };

/** The accounts, broker and pages servers, played. The broker may list the mock. */
function services(machines: string[] = []): void {
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const url = new URL(new Request(input, init).url);
    if (url.origin === ACCOUNTS) {
      if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
      if (url.pathname === "/v1/pages/token") return json(200, { token: "read-1", expires_in: 600, scope: "read" });
      return json(404, { error: "not_found", message: "not here" });
    }
    if (url.origin === BROKER) {
      if (url.pathname === "/v1/daemons") return json(200, { daemons: machines.map((_, each) => ({ daemon_id: `dmn_01HZX3KA4B8${each}`, name: `machine ${each}`, substrate: "mac", state: "online", channels: 0 })) });
      const asked = (JSON.parse(String(init?.body ?? (await new Request(input, init).text()))) as { daemon_id: string }).daemon_id;
      return json(200, { url: machines[Number(asked.slice(-1))], expires_in: 30 });
    }
    if (url.origin === PAGES) {
      if (url.pathname === "/v1/pages") return json(200, { pages: [entry] });
      if (url.pathname === `/v1/pages/${PAGE}/view`) return json(200, { page: PAGE, url: `${PAGES}/s/1/sig/${PAGE}/index.html`, expires: 4_102_444_800 });
    }
    return shut(input, init);
  });
}

type Opening = {
  publishedReply: boolean;
  /** Tap the machine's row before opening, as a person with a seat open would have. */
  tap?: boolean;
  /** The account lists the mock as its one machine. */
  brokered?: boolean;
  /** The bed's machine cannot find the publisher. The account lists one that can. */
  fallback?: boolean;
  /** Open by the page's own link in a fresh tab, not from the list. */
  link?: boolean;
  /** Every machine is down. */
  down?: boolean;
  /** The first machine cannot relay a reply and the account lists a second that can. */
  relayless?: boolean;
  /** The machine starts locked, as a browser's does until a passkey unlocks it. */
  locked?: boolean;
};

/** Signs in through the accounts hop, then opens the page. */
async function openPublished({ publishedReply, tap = false, brokered = false, fallback = false, link = false, down = false, locked = false, relayless = false }: Opening): Promise<HTMLElement> {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_PAGES_URL", PAGES);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone", publishedReply, noPublisher: fallback, lock: locked, passkey: locked });
  const second = fallback || relayless ? await bed.another({ publishedReply: true }) : null;
  const ws = (url: string) => url.replace(/^http/, "ws");
  services(second ? (relayless ? [ws(bed.mock.url), ws(second.mock.url)] : [ws(second.mock.url)]) : brokered ? [ws(bed.mock.url)] : []);
  other = second?.mock ?? null;
  const origin = location.origin;
  if (link) jsdom.reconfigure({ url: `${origin}/p/${PAGE}` });
  await bed.load();
  if (down) await bed.mock.stop();
  if (!link) void (await import("../lib/app.svelte")).signInThroughBrowser();
  const hop = await until(() => Object.values(sessionStorage).flatMap((value) => (value.startsWith("{") ? [JSON.parse(value) as { state?: string }] : [])).find((each) => each.state), "the hop to keep its state");
  jsdom.reconfigure({ url: `${origin}/?code=code-1&state=${hop.state}` });
  await bed.reload();
  if (tap) {
    fireEvent.click(await bed.host());
    const { app } = await import("../lib/app.svelte");
    await until(() => app.link.state === "live", "the machine to be live");
  }
  if (link) return screen.findByRole("dialog", { name: "Balance calls" });
  const card = await screen.findByRole("region", { name: "New pages for you" });
  fireEvent.click(within(card).getByRole("button", { name: "Balance calls" }));
  return screen.findByRole("dialog", { name: "Balance calls" });
}

it("sends a reply to the seat that published the page, from a machine that can relay it", async () => {
  const reader = await openPublished({ publishedReply: true, tap: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  // The welcome may land after the reader opens, and the box turns on then.
  await fireEvent.input(field, { target: { value: "ship it on Friday" } });
  await until(() => !within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "the box to turn on");
  fireEvent.click(within(reader).getByRole("button", { name: "Send" }));
  await until(() => reader.textContent?.includes("Sent to keen-beetle@ser8."), "the receipt naming the seat");
  expect(bed.mock.publishedReplies).toEqual([{ page: PAGE, body: "ship it on Friday" }]);
});

it("the reply box is one line until it is focused, so the page keeps the height (COI-6450)", async () => {
  const reader = await openPublished({ publishedReply: true, tap: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  expect(field.rows).toBe(1);
  fireEvent.focus(field);
  await until(() => field.rows >= 2, "the box to open while focused");
  fireEvent.blur(field);
  await until(() => field.rows === 1, "the box to close on blur");
});

it("keeps the box and the draft, with the reason, where the machine cannot relay a reply", async () => {
  const reader = await openPublished({ publishedReply: false, tap: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  expect(reader.textContent).toContain("This machine cannot pass a reply to the seat that published this page");
  await fireEvent.input(field, { target: { value: "still here" } });
  expect(within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "nothing can go from here").toBe(true);
  expect(field.value, "the draft stays").toBe("still here");
  expect(bed.mock.publishedReplies).toEqual([]);
});

it("takes a machine itself when none is attached, and the reply reaches the publishing seat", async () => {
  const reader = await openPublished({ publishedReply: true, brokered: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  await fireEvent.input(field, { target: { value: "no seat open here" } });
  await until(() => !within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "the box to turn on with no tap on a machine");
  fireEvent.click(within(reader).getByRole("button", { name: "Send" }));
  await until(() => reader.textContent?.includes("Sent to keen-beetle@ser8."), "the receipt naming the seat");
  expect(bed.mock.publishedReplies).toEqual([{ page: PAGE, body: "no seat open here" }]);
});

it("does the same for a page opened by its own link in a fresh tab", async () => {
  const reader = await openPublished({ publishedReply: true, brokered: true, link: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  await fireEvent.input(field, { target: { value: "from a link" } });
  await until(() => !within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "the box to turn on");
  fireEvent.click(within(reader).getByRole("button", { name: "Send" }));
  await until(() => reader.textContent?.includes("Sent to keen-beetle@ser8."), "the receipt naming the seat");
  expect(bed.mock.publishedReplies).toEqual([{ page: PAGE, body: "from a link" }]);
});

it("tries the next machine when the first cannot find the publisher, before showing a refusal", async () => {
  const reader = await openPublished({ publishedReply: true, fallback: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  await fireEvent.input(field, { target: { value: "second try" } });
  await until(() => !within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "the box to turn on");
  fireEvent.click(within(reader).getByRole("button", { name: "Send" }));
  await until(() => reader.textContent?.includes("Sent to keen-beetle@ser8."), "the receipt naming the seat");
  expect(bed.mock.publishedMisses, "the first machine was asked and could not find it").toEqual([PAGE]);
  expect(other!.publishedReplies).toEqual([{ page: PAGE, body: "second try" }]);
});

it("keeps the box too, and says so, while no machine is answering", async () => {
  const reader = await openPublished({ publishedReply: false, down: true });
  await within(reader).findByRole("textbox", { name: /^Reply to / });
  await until(() => reader.textContent?.includes("No machine is answering, so a reply cannot be sent"), "the reason");
  expect(within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled).toBe(true);
});

it("a locked browser unlocks inside the reader, and the draft it kept then reaches the publishing seat (COI-6342)", async () => {
  // The coilyco.dev page, where a passkey can run. A browser is locked until it does.
  Object.defineProperty(navigator, "credentials", { value: { create: async () => null, get: async () => null }, configurable: true });
  vi.stubGlobal("isSecureContext", true);
  vi.doMock("../lib/build", async (original) => ({ ...(await original<typeof import("../lib/build")>()), CAN_PASSKEY: true }));
  const reader = await openPublished({ publishedReply: true, tap: true, locked: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  await until(() => reader.textContent?.includes("This device is locked"), "the locked note");
  await fireEvent.input(field, { target: { value: "typed while locked" } });
  expect(within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "locked, so Send waits").toBe(true);
  expect(within(reader).getByRole("button", { name: "Unlock with passkey" }), "the way out is in the reader, not on a page behind it").toBeTruthy();
  bed.mock.unlockAll();
  await until(() => !within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "the box to turn on once unlocked");
  expect(field.value, "the draft stays").toBe("typed while locked");
  fireEvent.click(within(reader).getByRole("button", { name: "Send" }));
  await until(() => reader.textContent?.includes("Sent to keen-beetle@ser8."), "the receipt naming the seat");
  expect(bed.mock.publishedReplies).toEqual([{ page: PAGE, body: "typed while locked" }]);
});

it("offers Connect when no machine answers, says so when none does, and keeps the draft", async () => {
  const reader = await openPublished({ publishedReply: false, down: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  await fireEvent.input(field, { target: { value: "kept for later" } });
  fireEvent.click(await within(reader).findByRole("button", { name: "Connect to a machine" }));
  await until(() => reader.textContent?.includes("No machine answered"), "the answer that none did");
  expect(within(reader).getByRole("button", { name: "Connect to a machine" }), "and it can be tried again").toBeTruthy();
  expect(field.value, "the draft stays").toBe("kept for later");
});

it("offers another machine where the attached one cannot relay, and the reply goes through it", async () => {
  const reader = await openPublished({ publishedReply: false, relayless: true });
  const field = await within(reader).findByRole<HTMLTextAreaElement>("textbox", { name: /^Reply to / });
  await until(() => reader.textContent?.includes("This machine cannot pass a reply"), "the reason");
  await fireEvent.input(field, { target: { value: "through the other one" } });
  fireEvent.click(within(reader).getByRole("button", { name: "Try another machine" }));
  await until(() => !within(reader).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled, "the box to turn on through the second machine");
  fireEvent.click(within(reader).getByRole("button", { name: "Send" }));
  await until(() => reader.textContent?.includes("Sent to keen-beetle@ser8."), "the receipt naming the seat");
  expect(other!.publishedReplies).toEqual([{ page: PAGE, body: "through the other one" }]);
});
