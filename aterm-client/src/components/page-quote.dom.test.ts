// Quoting from a page into one reply draft (COI-5270, COI-5274): two quotes, one send,
// and the page still open after it, on a page a machine hosts and on a published one.
import { flushSync, mount, tick, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import HostedPageReader from "./HostedPageReader.svelte";
import PageReader from "./PageReader.svelte";
import { app } from "../lib/app.svelte";
import { PageStoreRefused } from "../lib/page-bridge";
import type { ReplyReceipt } from "../lib/protocol";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

const PAGE = "pg_abcdefghijklmnopqrst";

function open(send: (id: string, text: string) => Promise<ReplyReceipt>) {
  app.artifacts = { [PAGE]: { id: PAGE, session: "s1", title: "Launch plan", origin: "treehouse", url: "", html: "<p>Plan</p>", standing: false, waiting: true, seatEnded: false } };
  app.connection = { pageReply: send, subscribe: () => () => {} } as never;
  app.pageOpen = PAGE;
}

const select = (frame: HTMLIFrameElement, text: string) =>
  window.dispatchEvent(new MessageEvent("message", { source: frame.contentWindow, data: { treehouse: "selection", text, box: { left: 20, top: 100, right: 90, bottom: 116 } } }));

const quoteButton = () => [...document.querySelectorAll("button")].find((button) => button.textContent === "Quote");

it("quotes two sections into one draft, sends it once, and keeps the page open", async () => {
  const sent: string[] = [];
  open(async (_id, text) => (sent.push(text), { delivered: true }));
  const view = mount(PageReader, { target: document.body });
  await tick();
  const frame = document.querySelector("iframe")!;
  const box = document.querySelector("textarea")!;

  expect(quoteButton()).toBeUndefined();
  select(frame, "Ship on the 9th");
  await tick();
  quoteButton()!.click();
  await tick();
  expect(box.value).toBe("> Ship on the 9th\n\n");
  expect(quoteButton()).toBeUndefined();

  box.value += "Too early for me.";
  box.dispatchEvent(new Event("input", { bubbles: true }));
  select(frame, "Budget: two seats\nand a spare");
  await tick();
  quoteButton()!.click();
  await tick();
  expect(box.value).toBe("> Ship on the 9th\n\nToo early for me.\n\n> Budget: two seats\n> and a spare\n\n");

  box.value += "Fine.";
  box.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
  document.querySelector<HTMLButtonElement>("button[type=submit]")!.click();
  await vi.waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0]).toBe("> Ship on the 9th\n\nToo early for me.\n\n> Budget: two seats\n> and a spare\n\nFine.");
  await tick();
  expect(app.pageOpen).toBe(PAGE);
  expect(document.querySelector("iframe")).not.toBeNull();
  expect(document.querySelector("textarea")!.value).toBe("");
  void unmount(view);
  document.body.innerHTML = "";
});

it("ignores a selection from any window but the page's own, and a page with no reply box", async () => {
  open(async () => ({ delivered: true }));
  const view = mount(PageReader, { target: document.body });
  await tick();
  window.dispatchEvent(new MessageEvent("message", { source: window, data: { treehouse: "selection", text: "x", box: { left: 0, top: 0, right: 1, bottom: 1 } } }));
  await tick();
  expect(quoteButton()).toBeUndefined();
  void unmount(view);
  document.body.innerHTML = "";

  app.connection = { subscribe: () => () => {} } as never;
  const bare = mount(PageReader, { target: document.body });
  await tick();
  select(document.querySelector("iframe")!, "No box to quote into");
  await tick();
  expect(quoteButton()).toBeUndefined();
  void unmount(bare);
  document.body.innerHTML = "";
});

const PUBLISHED = "pg_jbljfcu2r44afjrekhaf";

function openPublished(send: (page: string, text: string) => Promise<ReplyReceipt>) {
  app.hostedPages.open = { page: PUBLISHED, title: "Income plan", url: `https://pages.example/s/1/sig/${PUBLISHED}/index.html`, expires: 1, load: 1 };
  app.connection = { publishedReply: send, subscribe: () => () => {} } as never;
}

it("quotes into a published page's draft, and a reply nobody got keeps the draft", async () => {
  const sent: string[] = [];
  let delivered = false;
  openPublished(async (page, text) => (sent.push(`${page}|${text}`), { delivered }));
  const view = mount(HostedPageReader, { target: document.body });
  await tick();
  const frame = document.querySelector("iframe")!;
  const box = document.querySelector("textarea")!;

  select(frame, "Start on the 21st");
  await tick();
  quoteButton()!.click();
  await tick();
  select(frame, "Rate: six hundred a day");
  await tick();
  quoteButton()!.click();
  await tick();
  expect(box.value).toBe("> Start on the 21st\n\n> Rate: six hundred a day\n\n");

  document.querySelector<HTMLButtonElement>("button[type=submit]")!.click();
  await vi.waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0]).toBe(`${PUBLISHED}|> Start on the 21st\n\n> Rate: six hundred a day`);
  await tick();
  expect(app.hostedPages.open?.page).toBe(PUBLISHED);
  expect(document.querySelector("textarea")!.value).not.toBe("");
  await vi.waitFor(() => expect(document.querySelector('[role="alert"]')?.textContent).toContain("Not sent"));

  delivered = true;
  document.querySelector<HTMLButtonElement>("button[type=submit]")!.click();
  await vi.waitFor(() => expect(sent).toHaveLength(2));
  await vi.waitFor(() => expect(document.querySelector("textarea")!.value).toBe(""));
  expect(app.hostedPages.open?.page).toBe(PUBLISHED);
  void unmount(view);
  document.body.innerHTML = "";
});

it.each([
  [{ delivered: true, seat: "eng-platform-ada@kserv" }, '[role="status"]', "Sent to eng-platform-ada@kserv."],
  [{ delivered: true, seat: "eng-platform-ada", queued: true }, '[role="status"]', "Queued for eng-platform-ada, which has not read it yet."],
  [new PageStoreRefused("no_publisher", "no machine that answered published this page"), '[role="alert"]', "Not sent. no machine that answered published this page"],
])("shows a receipt or a plain error under a published page", async (answer, where, words) => {
  openPublished(async () => {
    if (answer instanceof Error) throw answer;
    return answer;
  });
  const view = mount(HostedPageReader, { target: document.body });
  await tick();
  const box = document.querySelector("textarea")!;
  box.value = "ship it";
  box.dispatchEvent(new Event("input"));
  await tick();
  document.querySelector<HTMLButtonElement>("button[type=submit]")!.click();
  await vi.waitFor(() => expect(document.querySelector(`.reply ${where}`)?.textContent).toBe(words));
  void unmount(view);
  document.body.innerHTML = "";
});

it("names the seat that got a hosted page's reply, and says why a slow send is waiting", async () => {
  vi.useFakeTimers();
  let answer!: (receipt: ReplyReceipt) => void;
  open(() => new Promise<ReplyReceipt>((resolve) => (answer = resolve)));
  const view = mount(PageReader, { target: document.body });
  await tick();
  const box = document.querySelector("textarea")!;
  box.value = "ship it";
  box.dispatchEvent(new Event("input"));
  await tick();
  document.querySelector<HTMLButtonElement>("button[type=submit]")!.click();
  const status = () => document.querySelector('.reply [role="status"]')?.textContent;
  await vi.advanceTimersByTimeAsync(5_000);
  expect(status()).toContain("Still sending.");
  answer({ delivered: true, seat: "prod-director-griffin@kserv" });
  await vi.advanceTimersByTimeAsync(0);
  expect(status()).toBe("Sent to prod-director-griffin@kserv.");
  vi.useRealTimers();
  void unmount(view);
  document.body.innerHTML = "";
});

it("offers no quote, and a box that cannot send, on a published page when the machine cannot reply to it", async () => {
  openPublished(async () => ({ delivered: true }));
  app.connection = { subscribe: () => () => {} } as never;
  const view = mount(HostedPageReader, { target: document.body });
  await tick();
  select(document.querySelector("iframe")!, "Nowhere to send this");
  await tick();
  expect(quoteButton()).toBeUndefined();
  expect(document.querySelector("textarea"), "the box stays").not.toBeNull();
  expect(document.querySelector<HTMLButtonElement>("button[type=submit]")?.disabled, "with nothing to send through").toBe(true);
  void unmount(view);
  document.body.innerHTML = "";
  app.hostedPages.open = null;
});
