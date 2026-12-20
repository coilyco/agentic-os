// A link clicked in a page's frame opens outside it (COI-5431): the reporter a
// page carries, and what each reader does with what it posts.
import { mount, tick, unmount } from "svelte";
import { beforeEach, expect, it, vi } from "vitest";
import HostedPageReader from "./HostedPageReader.svelte";
import PageLinks from "./PageLinks.svelte";
import PageReader from "./PageReader.svelte";
import { app } from "../lib/app.svelte";
import { LINK_SCRIPT } from "../lib/page-links";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

const LINEAR = "https://linear.app/coilyco/issue/COI-5431";
const tab = vi.fn();

beforeEach(() => {
  tab.mockReset();
  window.open = tab as never;
});

const post = (from: HTMLIFrameElement | Window | null | undefined, data: unknown) => window.dispatchEvent(new MessageEvent("message", { source: (from instanceof HTMLIFrameElement ? from.contentWindow : from) as MessageEventSource, data }));
const link = (url: string) => ({ treehouse: "open-link", url });

// The page side as a page runs it, with a recording parent and the given location.
// `handled` is the page's own click handler on the link.
function reporter(base: string, href: string, handled?: (event: Event) => void): unknown[] {
  const posted: unknown[] = [];
  const added = vi.spyOn(window, "addEventListener");
  new Function("parent", "location", LINK_SCRIPT)({ postMessage: (message: unknown) => posted.push(message) }, new URL(base));
  const listeners = added.mock.calls.filter(([type]) => type === "click");
  added.mockRestore();
  const anchor = document.createElement("a");
  anchor.setAttribute("href", href);
  if (handled) anchor.addEventListener("click", handled);
  document.body.append(anchor);
  const stop = (event: Event) => event.preventDefault();
  for (const [type, listener] of listeners) window.addEventListener(type, listener as EventListener);
  // After the reporter, so jsdom does not navigate on a link the reporter left alone.
  window.addEventListener("click", stop);
  anchor.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  window.removeEventListener("click", stop);
  for (const [type, listener] of listeners) window.removeEventListener(type, listener as EventListener);
  anchor.remove();
  delete (window as unknown as Record<string, unknown>).__thl;
  return posted;
}

it("the page reports a link to another site and stops the frame loading it", () => {
  expect(reporter("about:srcdoc", LINEAR)).toEqual([{ treehouse: "open-link", url: LINEAR }]);
});

it("the page keeps an in-page anchor, another file of its own page, and a click it handled", () => {
  const own = "https://pages.example/s/1/sig/pg_a/index.html";
  expect(reporter("about:srcdoc", "#section")).toEqual([]);
  expect(reporter(own, `${own}#top`)).toEqual([]);
  expect(reporter(own, "detail.html")).toEqual([]);
  expect(reporter(own, LINEAR)).toEqual([{ treehouse: "open-link", url: LINEAR }]);
  expect(reporter("about:srcdoc", LINEAR, (event) => event.preventDefault())).toEqual([]);
  expect(reporter("about:srcdoc", "mailto:kai@example.com")).toEqual([]);
});

it("opens what the frame posts, from the frame's own window and no other", async () => {
  const frame = { contentWindow: {} } as HTMLIFrameElement;
  const failures: string[] = [];
  const view = mount(PageLinks, { target: document.body, props: { frame, onfail: (message: string) => failures.push(message) } });
  await tick();
  post(window, link(LINEAR));
  await tick();
  expect(tab).not.toHaveBeenCalled();
  post(frame.contentWindow, link("javascript:alert(1)"));
  await tick();
  expect(tab).not.toHaveBeenCalled();
  post(frame.contentWindow, link(LINEAR));
  await vi.waitFor(() => expect(tab).toHaveBeenCalledWith(LINEAR, "_blank", "noopener,noreferrer"));
  await vi.waitFor(() => expect(failures).toEqual([""]));
  post(frame.contentWindow, link("https://example.com/"));
  await tick();
  expect(tab).toHaveBeenCalledTimes(1);
  void unmount(view);
});

it("in the app it asks the system browser, since window.open does nothing there, and a refusal is said with the address", async () => {
  const invoke = vi.fn().mockResolvedValueOnce(undefined).mockRejectedValueOnce("no browser");
  (window as unknown as { __TAURI__?: unknown }).__TAURI__ = { core: { invoke } };
  const frame = { contentWindow: {} } as HTMLIFrameElement;
  const failures: Array<[string, string]> = [];
  const view = mount(PageLinks, { target: document.body, props: { frame, onfail: (message: string, address: string) => failures.push([message, address]) } });
  post(frame.contentWindow, link(LINEAR));
  await vi.waitFor(() => expect(failures).toHaveLength(1));
  expect(invoke).toHaveBeenCalledWith("plugin:opener|open_url", { url: LINEAR });
  expect(tab).not.toHaveBeenCalled();
  expect(failures[0]).toEqual(["", ""]);
  await new Promise((resolve) => setTimeout(resolve, 850));
  post(frame.contentWindow, link("https://example.com/"));
  await vi.waitFor(() => expect(failures).toHaveLength(2));
  expect(failures[1]![0]).toContain("did not open in the browser: no browser");
  expect(failures[1]![1]).toBe("https://example.com/");
  delete (window as unknown as { __TAURI__?: unknown }).__TAURI__;
  void unmount(view);
});

it("a page kept by this host opens a link outside", async () => {
  app.artifacts = { pg_abcdefghijklmnopqrst: { id: "pg_abcdefghijklmnopqrst", session: "s1", title: "Plan", origin: "treehouse", url: "", html: "<a href='https://linear.app'>x</a>", standing: false, waiting: false, seatEnded: false } };
  app.connection = { subscribe: () => () => {} } as never;
  app.pageOpen = "pg_abcdefghijklmnopqrst";
  const view = mount(PageReader, { target: document.body });
  await tick();
  const frame = document.querySelector("iframe")!;
  expect(frame.getAttribute("sandbox")).toBe("allow-scripts allow-forms");
  post(frame, link(LINEAR));
  await vi.waitFor(() => expect(tab).toHaveBeenCalledWith(LINEAR, "_blank", "noopener,noreferrer"));
  void unmount(view);
  document.body.innerHTML = "";
});

it("a published page opens a link outside too", async () => {
  app.hostedPages.open = { page: "pg_jbljfcu2r44afjrekhaf", title: "Income plan", url: "https://pages.example/s/1/sig/pg_jbljfcu2r44afjrekhaf/index.html", expires: 1, load: 1 };
  app.connection = { subscribe: () => () => {} } as never;
  const view = mount(HostedPageReader, { target: document.body });
  await tick();
  post(document.querySelector("iframe")!, link(LINEAR));
  await vi.waitFor(() => expect(tab).toHaveBeenCalledWith(LINEAR, "_blank", "noopener,noreferrer"));
  void unmount(view);
  document.body.innerHTML = "";
});
