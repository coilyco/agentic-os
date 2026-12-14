// COI-4800: no standing Reload on a page. A quiet chip shows once it is published over,
// and the app, which has no browser Reload, keeps one behind More.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.unstubAllEnvs();
});

const entry = (updated: string) => ({ page: "pg_1", title: "Plan", files: 1, bytes: 1, created: "2026-01-01T00:00:00Z", updated });
const state = async () => (await import("../lib/app.svelte")).app.hostedPages;
async function openPage() {
  Object.assign(await state(), { list: [entry("first")], open: { page: "pg_1", title: "Plan", url: "https://pages.invalid/s/1/sig/pg_1/index.html", load: 1, updated: "first" } });
  return screen.findByRole("dialog", { name: "Plan" });
}

it("shows nothing to press until the page is published over", async () => {
  bed = await startBed();
  await bed.load();
  const reader = await openPage();
  expect(within(reader).queryByRole("button", { name: /reload|more/i })).toBeNull();

  (await state()).list = [entry("second")];
  await until(() => within(reader).queryByRole("button", { name: "Updated, reload" }), "the chip");

  (await state()).open!.updated = "second";
  await until(() => !within(reader).queryByRole("button", { name: "Updated, reload" }), "the chip to go");
});

it("keeps a Reload behind More in the app, and Escape closes that first", async () => {
  vi.stubEnv("VITE_ATERM_APP", "1");
  bed = await startBed();
  await bed.load();
  const reader = await openPage();
  fireEvent.click(within(reader).getByRole("button", { name: "More" }));
  const item = await until(() => within(reader).queryByRole("menuitem", { name: "Reload" }), "the menu");
  fireEvent.keyDown(item, { key: "Escape" });
  await until(() => !within(reader).queryByRole("menu"), "the menu to close");
  expect(screen.queryByRole("dialog", { name: "Plan" }), "the page stays").not.toBeNull();
});

it("answers a menu's reload event, so the menu knows the client heard it", async () => {
  bed = await startBed();
  await bed.load();
  await openPage();
  const { RELOAD_EVENT } = await import("../lib/reload");
  await until(() => !window.dispatchEvent(new Event(RELOAD_EVENT, { cancelable: true })), "the event to be handled");
});
