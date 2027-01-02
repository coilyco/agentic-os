// COI-6279: the Android app saves where it is, and an app the system discarded reopens
// there. Scroll inside a page frame needs a real engine, so it is proved in Chrome.
import { afterEach, expect, it, vi } from "vitest";
import { screen, SEATS, startBed, until, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.unstubAllEnvs();
});

// The app's own host, fixed so the build can name it before the mock listens.
const PORT = 7613;
const asApp = () => {
  vi.stubEnv("VITE_ATERM_APP", "1");
  vi.stubEnv("VITE_ATERM_LOCAL_HOST", `ws://127.0.0.1:${PORT}/`);
};
const PAGE = `pg_${"b".repeat(20)}`;
const kept = { id: PAGE, origin: "treehouse", title: "Cycle 17 checklist", url: "", html: "<p>sixty-two items</p>", standing: true, waiting: false };
const SPOT = "aterm.spot.v1";
const saved = (value: Record<string, unknown>) => localStorage.setItem(SPOT, JSON.stringify({ at: Date.now(), ...value }));
const dialog = () => screen.queryByRole("dialog", { name: "Cycle 17 checklist" });

// First, since the app's history listeners outlive a test and would move the address.
it("lets an address that names a page win over the saved place", async () => {
  asApp();
  bed = await startBed({ port: PORT, device: "phone", artifacts: true, pageStore: true });
  saved({ kind: "seat", seat: SEATS.imp.id, tab: null, sheet: false });
  jsdom.reconfigure({ url: `${location.origin}/p/${PAGE}` });
  await bed.load();
  // A pause, since the saved seat would open a beat after the host attaches.
  await new Promise((done) => setTimeout(done, 3000));
  expect(location.pathname).toBe(`/p/${PAGE}`);
  expect(localStorage.getItem(SPOT), "the saved seat is let go").toBeNull();
  expect(document.querySelector(".xterm"), "not the saved seat").toBeNull();
});

it("saves the open page as it is opened, and forgets it when the person goes back", async () => {
  asApp();
  bed = await startBed({ port: PORT, device: "phone", artifacts: true, pageStore: true });
  bed.mock.addArtifact(SEATS.imp.id, kept);
  await bed.load();
  const { openPage, closePage } = await import("../lib/app.svelte");
  await until(() => (document.querySelector(".xterm") ? true : screen.queryByRole("region", { name: "Seats" })), "the app to settle");
  openPage(PAGE);
  await until(() => JSON.parse(localStorage.getItem(SPOT) ?? "null")?.page === PAGE, "the page to be saved");
  expect(JSON.parse(localStorage.getItem(SPOT)!)).toMatchObject({ kind: "page", page: PAGE });
  closePage();
  await until(() => localStorage.getItem(SPOT) === null, "the saved place to go");
});

it("reopens the saved page on a cold start, once its machine is back", async () => {
  asApp();
  bed = await startBed({ port: PORT, device: "phone", artifacts: true, pageStore: true });
  bed.mock.addArtifact(SEATS.imp.id, kept);
  saved({ kind: "page", page: PAGE, host: null, scroll: 480 });
  await bed.reload();
  await until(dialog, "the reader to open by itself");
  expect(JSON.parse(localStorage.getItem(SPOT)!)).toMatchObject({ kind: "page", page: PAGE, scroll: 480 });
});

it("falls back to home, saying nothing, when the saved page is gone", async () => {
  asApp();
  bed = await startBed({ port: PORT, device: "phone", artifacts: true, pageStore: true });
  saved({ kind: "page", page: PAGE, host: null, scroll: 0 });
  await bed.reload();
  const { pageWait } = await import("../lib/push.svelte");
  await until(() => pageWait.page === PAGE && pageWait.quiet, "the restore to look for the page");
  // What the machines and the pages server answer once none keeps it.
  Object.assign(pageWait, { missing: [], removed: true });
  await until(() => localStorage.getItem(SPOT) === null, "the saved place to be dropped");
  expect(pageWait.page).toBeNull();
  expect(dialog()).toBeNull();
  expect(screen.queryByText(/removed|gone/i)).toBeNull();
});

it("reopens the saved seat and its sidebar sheet", async () => {
  asApp();
  bed = await startBed({ port: PORT, device: "phone" });
  saved({ kind: "seat", seat: SEATS.imp.id, tab: "terminal", sheet: true });
  await bed.reload();
  await until(() => document.querySelector(".xterm"), "the saved seat to open");
  expect(JSON.parse(localStorage.getItem(SPOT)!)).toMatchObject({ kind: "seat", seat: SEATS.imp.id, tab: "terminal", sheet: true });
});

it("restores nothing outside the Android app", async () => {
  bed = await startBed({ device: "phone", artifacts: true, pageStore: true });
  bed.mock.addArtifact(SEATS.imp.id, kept);
  saved({ kind: "page", page: PAGE, host: null, scroll: 0 });
  await bed.reload();
  await until(() => screen.queryByRole("heading", { name: "Pick a host" }), "home");
  expect(dialog()).toBeNull();
});
