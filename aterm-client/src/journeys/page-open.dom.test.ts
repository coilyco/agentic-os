// COI-4965: the page More menu opens and shares a page, and its address opens it again.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.restoreAllMocks();
});

const PAGE = `pg_${"a".repeat(20)}`;
const kept = { id: PAGE, origin: "treehouse", title: "Balance calls", url: "", html: "<p>four calls</p>", standing: true, waiting: false };
const artifact = { id: "desk-1", title: "Desk", url: "https://claude.ai/artifact/desk-1", html: "<p>desk</p>", standing: true, waiting: false };

async function reading(id: string, title: string): Promise<HTMLElement> {
  const { app, openPage } = await import("../lib/app.svelte");
  await until(() => app.artifacts[id], "the page to arrive");
  openPage(id);
  return until(() => screen.queryByRole("dialog", { name: title }), "the reader");
}

async function onAHost(page: Record<string, unknown>): Promise<void> {
  bed = await startBed({ artifacts: true, pageStore: true });
  bed.mock.addArtifact(SEATS.imp.id, page);
  await bed.load();
  fireEvent.click(await bed.host());
}

const menu = async (reader: HTMLElement) => {
  fireEvent.click(within(reader).getByRole("button", { name: "More" }));
  return until(() => within(reader).queryByRole("menu"), "the menu");
};

it("opens a kept page at the hosting daemon's own address", async () => {
  const opened = vi.spyOn(window, "open").mockReturnValue(null);
  await onAHost(kept);
  const reader = await reading(PAGE, "Balance calls");
  const items = await menu(reader);
  expect(within(items).queryByRole("menuitem", { name: "Share" }), "no share sheet off Android").toBeNull();
  fireEvent.click(within(items).getByRole("menuitem", { name: "Open in browser" }));
  expect(opened).toHaveBeenCalledWith(`${bed.mock.url.replace(/^ws/, "http").replace(/\/$/, "")}/?page=${PAGE}`, "_blank", "noopener,noreferrer");
  await until(() => !within(reader).queryByRole("menu"), "the menu to close");
});

it("shares a page from the Android app, through its own plugin", async () => {
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (Linux; Android 15)");
  const invoke = vi.fn(async (_command: string, _args?: unknown) => null);
  vi.stubGlobal("__TAURI__", { core: { invoke } });
  await onAHost(artifact);
  const reader = await reading("desk-1", "Desk");
  fireEvent.click(within(await menu(reader)).getByRole("menuitem", { name: "Share" }));
  await until(() => invoke.mock.calls.find(([command]) => command === "plugin:sharetarget|share"), "the share");
  expect(invoke).toHaveBeenCalledWith("plugin:sharetarget|share", { url: artifact.url, title: "Desk" });
});

it("walks the menu by keyboard, and Escape closes only the menu", async () => {
  await onAHost(artifact);
  const reader = await reading("desk-1", "Desk");
  const items = await menu(reader);
  const first = within(items).getByRole("menuitem", { name: "Open in browser" });
  await until(() => document.activeElement === first, "focus on the first item");
  fireEvent.keyDown(first, { key: "Escape" });
  await until(() => !within(reader).queryByRole("menu"), "the menu to close");
  expect(document.activeElement).toBe(within(reader).getByRole("button", { name: "More" }));
  expect(screen.queryByRole("dialog", { name: "Desk" }), "the page stays").not.toBeNull();
});

it("opens the page a daemon's own address names, with nothing to tap", async () => {
  bed = await startBed({ artifacts: true, pageStore: true });
  bed.mock.addArtifact(SEATS.imp.id, kept);
  jsdom.reconfigure({ url: `${bed.mock.url.replace(/^ws/, "http").replace(/\/$/, "")}/?page=${PAGE}` });
  await bed.load();
  await until(() => screen.queryByRole("dialog", { name: "Balance calls" }), "the reader to open by itself");
  expect(window.location.search, "the address no longer names it").toBe("");
});
