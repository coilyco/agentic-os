// Quoting from a hosted page into one reply draft (COI-5270): two quotes, one send,
// and the page still open after it.
import { flushSync, mount, tick, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import PageReader from "./PageReader.svelte";
import { app } from "../lib/app.svelte";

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

function open(send: (id: string, text: string) => Promise<{ delivered: boolean }>) {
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
