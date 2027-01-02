// the pinned tiles, mounted alone on fixture frames until a daemon sends them.
import { flushSync, mount, tick, unmount } from "svelte";
import { screen, within } from "@testing-library/dom";
import { afterEach, expect, it, vi } from "vitest";
import Widgets from "./Widgets.svelte";
import HostPanel from "../panels/HostPanel.svelte";
import { app } from "../lib/app.svelte";
import { TYPING_OPEN } from "../lib/typing";
import { decodeWidgets } from "../lib/widgets";
import { usageFrame, widgetFrames } from "../testing/widget-frames";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

let view: ReturnType<typeof mount> | undefined;
afterEach(() => {
  if (view) void unmount(view);
  app.widgets = [];
  app.connection = null;
  app.hosts = [];
  app.selectedHostId = app.attachedHostId = null;
  app.typing = TYPING_OPEN;
  document.body.innerHTML = "";
});

function show(frames = widgetFrames(Date.now())): void {
  app.widgets = decodeWidgets(frames);
  view = mount(Widgets, { target: document.body });
  flushSync();
}
const tile = (name: string) => within(screen.getByRole("article", { name }));
const click = (element: HTMLElement) => {
  element.click();
  flushSync();
};

it("draws no section at all when there are no widgets", () => {
  show([]);
  expect(screen.queryByRole("heading")).toBeNull();
});

it("says what each tile has, and what it is missing", () => {
  show();
  expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("Widgets 4");
  expect(tile("Disk on the build box").getByText(/Waiting for first data/)).toBeTruthy();
  expect(tile("Market").getByText(/Not allowed to update/)).toBeTruthy();
  expect(tile("Open pull requests").getByText("+2 more")).toBeTruthy();
  expect(tile("Review pass").getByRole("progressbar").getAttribute("aria-valuetext")).toBe("7 of 12");
});

it("shows someone else's markup as words", () => {
  show([{ id: "wg_x", definition: { format: "treehouse.widget.v1", title: "<img src=x>", blocks: [{ type: "text", text: "{t}" }] }, data: { t: "<script>alert(1)</script>" }, data_at: new Date().toISOString() }]);
  expect(document.querySelector("img, script")).toBeNull();
  expect(screen.getByText("<script>alert(1)</script>")).toBeTruthy();
});

it("asks before removing, with focus on keeping it, and Escape keeps it", async () => {
  const removed: string[] = [];
  app.connection = { hasWidgets: true, removeWidget: (id: string) => removed.push(id) } as never;
  show();
  click(screen.getByRole("button", { name: "Remove widget Market" }));
  await tick();
  await tick();
  const keep = tile("Market").getByRole("button", { name: "Keep it" });
  expect(document.activeElement).toBe(keep);
  keep.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  flushSync();
  expect(tile("Market").queryByRole("button", { name: "Keep it" })).toBeNull();
  click(screen.getByRole("button", { name: "Remove widget Market" }));
  click(tile("Market").getByRole("button", { name: "Remove it" }));
  expect(removed).toEqual(["wg_market"]);
  // The tile waits for the daemon's next set.
  expect(screen.getByRole("article", { name: "Market" })).toBeTruthy();
});

it("shows the tiles on a read-only device's host page, with nothing to remove them", () => {
  app.hosts = [{ id: "h", label: "box", address: "box", kind: "mock", status: { kind: "online" } } as never];
  app.selectedHostId = app.attachedHostId = "h";
  app.typing = { allowed: false, reason: "passkey_required" };
  app.widgets = decodeWidgets(widgetFrames(Date.now()));
  view = mount(HostPanel, { target: document.body });
  flushSync();
  expect(tile("Market").getByText(/Not allowed to update/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Remove widget/ })).toBeNull();
});

it("offers the home screen only inside the Android app, and says how when Android will not", async () => {
  show();
  expect(screen.queryByRole("button", { name: "Add to home screen" })).toBeNull();
  if (view) void unmount(view);
  document.body.innerHTML = "";
  const invoke = vi.fn(async () => ({ asked: false }));
  vi.stubGlobal("__TAURI__", { core: { invoke } });
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (Linux; Android 16)");
  app.attachedHostId = "saved:mac";
  show();
  click(tile("Market").getByRole("button", { name: "Add to home screen" }));
  await vi.waitFor(() => expect(tile("Market").getByRole("alert").textContent).toMatch(/pick Widgets/));
  expect(invoke).toHaveBeenCalledWith("plugin:homewidgets|pin", { host: "saved:mac", id: "wg_market" });
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  app.attachedHostId = null;
});

it("draws the plan usage as two bars above the tiles, and not as a tile too", () => {
  show([usageFrame(Date.now()), ...widgetFrames(Date.now())]);
  const usage = within(screen.getByRole("region", { name: "Claude plan usage" }));
  expect(usage.getByRole("progressbar", { name: "Week usage" }).getAttribute("aria-valuetext")).toBe("86.8%");
  expect(usage.getByRole("progressbar", { name: "5-hour usage" }).getAttribute("aria-valuetext")).toBe("31.2%");
  expect(usage.getByText(/over 80%/)).toBeTruthy();
  expect(screen.getByRole("heading", { level: 2, name: /^Widgets/ }).textContent).toBe("Widgets 4");
  expect(screen.queryByRole("article", { name: "Claude plan usage" })).toBeNull();
});

it("says usage is unavailable when the daemon has sent no reading, and draws the rest", () => {
  const frame = usageFrame(Date.now()) as Record<string, unknown>;
  delete frame.data;
  delete frame.data_at;
  show([frame]);
  const usage = within(screen.getByRole("region", { name: "Claude plan usage" }));
  expect(usage.getByText("Usage unavailable")).toBeTruthy();
  expect(usage.queryByRole("progressbar")).toBeNull();
  expect(screen.queryByRole("heading", { name: /^Widgets/ })).toBeNull();
});
