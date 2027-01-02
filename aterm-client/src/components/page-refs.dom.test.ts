// A tracker ref in a seat's page becomes a link with its title and status (COI-6369): the
// hydrator a page carries, and what the client answers it with.
import { mount, tick, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import PageRefs from "./PageRefs.svelte";
import { app } from "../lib/app.svelte";
import { REFS_SCRIPT } from "../lib/page-refs";
import type { LinkChannel, LinkResult } from "../lib/link-refs";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

const ISSUE = "https://linear.app/coilyco/issue/COI-326/kai-server-privileged-ansible";
const ANSWER: LinkResult = { ref: "COI-326", source: "linear", state: "ok", key: "COI-326", url: ISSUE, title: "Privileged ansible cannot converge", status: { name: "Backlog", type: "backlog" } };
const PATTERNS = [{ source: "linear", pattern: "\\bCOI-\\d+\\b" }];

afterEach(() => {
  document.body.innerHTML = "";
  app.connection = null;
});

// The page as its frame runs it: its own window, with this one as the parent.
function framed(body: string): { win: Window & typeof globalThis; asked: unknown[]; reply(links: unknown[]): void } {
  const iframe = document.createElement("iframe");
  document.body.append(iframe);
  const win = iframe.contentWindow as Window & typeof globalThis;
  win.document.body.innerHTML = body;
  const asked: unknown[] = [];
  window.addEventListener("message", (event) => {
    if ((event.data as { treehouse?: string } | null)?.treehouse === "refs") asked.push(event.data);
  });
  win.eval(REFS_SCRIPT);
  return { win, asked, reply: (links) => win.dispatchEvent(new win.MessageEvent("message", { source: win.parent, data: { treehouse: "refs-resolved", links } })) };
}

it("the page asks for the refs it prints, and draws each answer as a link with title and status", async () => {
  const page = framed("<p id=t>See COI-326 and COI-326, then ABC-9.</p>");
  await vi.waitFor(() => expect(page.asked).toEqual([{ treehouse: "refs", refs: ["COI-326", "ABC-9"] }]));
  page.reply([{ ref: "COI-326", url: ISSUE, title: ANSWER.title, status: "Backlog" }]);
  const text = page.win.document.getElementById("t")!;
  const links = [...text.querySelectorAll("a")];
  expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual([["COI-326", ISSUE], ["COI-326", ISSUE]]);
  expect(text.textContent).toBe("See COI-326 Privileged ansible cannot converge (Backlog) and COI-326 Privileged ansible cannot converge (Backlog), then ABC-9.");
});

it("the page leaves a ref in code, in a link, in an address, and one nobody answered", async () => {
  const page = framed(`<p id=t><code>COI-326</code> <a href="https://x.test">COI-326</a> https://linear.app/coilyco/issue/COI-326/slug and COI-7</p>`);
  await vi.waitFor(() => expect(page.asked).toHaveLength(1));
  expect(page.asked).toEqual([{ treehouse: "refs", refs: ["COI-7"] }]);
  page.reply([{ ref: "COI-326", url: ISSUE, title: "x" }]);
  expect(page.win.document.getElementById("t")!.querySelectorAll("a")).toHaveLength(1);
  expect(page.win.document.getElementById("t")!.textContent).toBe("COI-326 COI-326 https://linear.app/coilyco/issue/COI-326/slug and COI-7");
});

it("the page takes an answer only from its parent, only with an https address", async () => {
  const page = framed("<p id=t>COI-326</p>");
  await vi.waitFor(() => expect(page.asked).toHaveLength(1));
  page.win.dispatchEvent(new page.win.MessageEvent("message", { source: page.win, data: { treehouse: "refs-resolved", links: [{ ref: "COI-326", url: ISSUE, title: "forged" }] } }));
  page.reply([{ ref: "COI-326", url: "javascript:alert(1)", title: "x" }]);
  page.reply([{ ref: "COI-326", url: "http://linear.app/x", title: "x" }]);
  expect(page.win.document.getElementById("t")!.querySelector("a")).toBeNull();
});

it("the page hydrates what its own scripts write later, and sets a title as text", async () => {
  const page = framed("<div id=t></div>");
  page.reply([{ ref: "COI-326", url: ISSUE, title: "<img src=x onerror=alert(1)>" }]);
  const late = page.win.document.createElement("p");
  late.textContent = "late COI-326";
  page.win.document.getElementById("t")!.append(late);
  await vi.waitFor(() => expect(late.querySelector("a")).not.toBeNull(), { timeout: 2000 });
  expect(late.querySelector("img")).toBeNull();
  expect(late.textContent).toContain("<img src=x onerror=alert(1)>");
});

const channel = (answer: (refs: readonly string[]) => Promise<readonly LinkResult[]>): LinkChannel => ({ patterns: PATTERNS, resolve: vi.fn(answer) });
const ask = (from: unknown, refs: string[]) => window.dispatchEvent(new MessageEvent("message", { source: from as MessageEventSource, data: { treehouse: "refs", refs } }));

it("the client resolves what the frame asked for and answers that frame alone", async () => {
  const links = channel(async (refs) => refs.map((ref) => ({ ...ANSWER, ref })));
  app.connection = { links } as never;
  const posted = vi.fn();
  const frame = { contentWindow: { postMessage: posted } } as unknown as HTMLIFrameElement;
  const view = mount(PageRefs, { target: document.body, props: { frame } });
  await tick();
  ask({}, ["COI-326"]);
  await tick();
  expect(links.resolve).not.toHaveBeenCalled();
  ask(frame.contentWindow, ["COI-326", "ABC-9"]);
  await vi.waitFor(() => expect(posted).toHaveBeenCalled());
  expect(links.resolve).toHaveBeenCalledWith(["COI-326"]);
  expect(posted).toHaveBeenCalledWith({ treehouse: "refs-resolved", links: [{ ref: "COI-326", url: ISSUE, title: ANSWER.title, status: "Backlog" }] }, "*");
  void unmount(view);
});

it("the client answers nothing while the device is locked, and answers once the host arrives", async () => {
  const links = channel(async (refs) => refs.map((ref) => ({ ...ANSWER, ref })));
  const posted = vi.fn();
  const frame = { contentWindow: { postMessage: posted } } as unknown as HTMLIFrameElement;
  const view = mount(PageRefs, { target: document.body, props: { frame } });
  await tick();
  ask(frame.contentWindow, ["COI-326"]);
  await tick();
  expect(posted).not.toHaveBeenCalled();
  app.connection = { links } as never;
  await vi.waitFor(() => expect(posted).toHaveBeenCalledTimes(1));
  void unmount(view);
});

it("the client leaves the page as written when the connector fails", async () => {
  app.connection = { links: channel(async () => Promise.reject(new Error("passkey_required"))) } as never;
  const posted = vi.fn();
  const frame = { contentWindow: { postMessage: posted } } as unknown as HTMLIFrameElement;
  const view = mount(PageRefs, { target: document.body, props: { frame } });
  ask(frame.contentWindow, ["COI-326"]);
  await new Promise((done) => setTimeout(done, 50));
  expect(posted).not.toHaveBeenCalled();
  void unmount(view);
});
