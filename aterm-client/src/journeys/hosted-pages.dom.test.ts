// a hosted page is framed from its signed URL, scripts only, no referrer.
// The sign-in, the broker and the sandbox the browser enforces on what runs inside are
// not here: the build that names them, and a real engine, are what they need.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

// The bed loads a fresh app each time, so the state is read after it has.
const state = async () => (await import("../lib/app.svelte")).app.hostedPages;

it("frames a page with scripts only and no referrer, and Back closes it", async () => {
  bed = await startBed();
  await bed.load();
  Object.assign(await state(), { open: { page: "pg_1", title: "Launch checklist", url: "https://pages.invalid/s/1/sig/pg_1/index.html", load: 1 } });
  const reader = await screen.findByRole("dialog", { name: "Launch checklist" });
  const frame = reader.querySelector("iframe")!;
  expect(frame.getAttribute("sandbox"), "scripts, forms and downloads, never the app's own origin").toBe("allow-scripts allow-forms allow-downloads");
  expect(frame.getAttribute("referrerpolicy")).toBe("no-referrer");
  expect(frame.getAttribute("title")).toBe("Launch checklist");
  fireEvent.click(within(reader).getByRole("button", { name: "Back" }));
  await until(() => !screen.queryByRole("dialog", { name: "Launch checklist" }), "the reader to close");
});

it("shows no Read aloud on a hosted page (COI-6462)", async () => {
  bed = await startBed();
  await bed.load();
  Object.assign(await state(), { open: { page: "pg_1", title: "Launch checklist", url: "https://pages.invalid/s/1/sig/pg_1/index.html", load: 1 } });
  const reader = await screen.findByRole("dialog", { name: "Launch checklist" });
  await new Promise((resolve) => setTimeout(resolve, 100));
  expect(within(reader).queryByRole("button", { name: /Read this page aloud/ })).toBeNull();
});

const published = (page: string, title: string) => ({ page, title, files: 1, bytes: 1, created: new Date().toISOString(), updated: new Date().toISOString() });

async function signedIn(list: ReturnType<typeof published>[]): Promise<void> {
  const { app } = await import("../lib/app.svelte");
  app.accounts.status = "signed-in";
  Object.assign(app.hostedPages, { configured: true, listed: true, list });
}

it("lists published pages beside the seats and cards a new one until it is put away", async () => {
  bed = await startBed();
  await bed.load();
  await signedIn([published("pg_1", "Every system, every identity")]);

  const card = await screen.findByRole("region", { name: "New pages for you" });
  const open = within(card).getByRole("button", { name: "Every system, every identity" });
  // The band clamps this element, at its end only (COI-5466). jsdom cannot measure it.
  expect(open.querySelector(".label")?.textContent).toBe("Every system, every identity");
  const list = await screen.findByRole("region", { name: /^Pages for you/ });
  within(list).getByRole("button", { name: /^Every system, every identity/ });

  fireEvent.click(within(card).getByRole("button", { name: "Dismiss the new page" }));
  await until(() => !screen.queryByRole("region", { name: "New pages for you" }), "the card to go");
  expect(Object.keys((await import("../lib/app.svelte")).app.pagesSeen)).toEqual(["pg_1"]);
});

it("puts a published page away from the no-host screen, and brings it back (COI-5253)", async () => {
  bed = await startBed();
  await bed.load();
  await signedIn([published("pg_1", "Every system, every identity"), published("pg_2", "Release plan")]);

  const list = await screen.findByRole("region", { name: /^Pages for you/ });
  fireEvent.click(within(list).getByRole("button", { name: "Dismiss Every system, every identity" }));
  await until(() => !within(list).queryByRole("button", { name: /^Every system, every identity/ }), "the page to leave the list");
  within(list).getByRole("button", { name: /^Release plan/ });

  fireEvent.click(within(list).getByRole("button", { name: /^Dismissed \(1\)/ }));
  fireEvent.click(await within(list).findByRole("button", { name: "Restore Every system, every identity" }));
  await until(() => within(list).queryByRole("button", { name: /^Dismissed/ }) === null || within(list).queryByRole("button", { name: /^Every system, every identity/ }), "the page to come back");
});

it("drops a removed page from the list without a reload, and the open reader says so (COI-5636)", async () => {
  bed = await startBed();
  await bed.load();
  await signedIn([published("pg_1", "Every system, every identity"), published("pg_2", "Release plan")]);
  Object.assign(await state(), { open: { page: "pg_1", title: "Every system, every identity", url: "https://pages.invalid/s/1/sig/pg_1/index.html", load: 1, removed: true } });
  const reader = await screen.findByRole("dialog", { name: "Every system, every identity" });
  within(reader).getByText("This page was removed. Go Back to the list.");
  expect(reader.querySelector("iframe"), "no stale copy stays framed").toBeNull();
});

it("opens the seat that published a page, on its machine, and shows no button when the page names none", async () => {
  bed = await startBed({ daemonId: "dmn_test" });
  await bed.load();
  fireEvent.click(await bed.host());
  const { app } = await import("../lib/app.svelte");
  await until(() => app.hosts.some((each) => each.daemonId === "dmn_test"), "the machine to say who it is");
  const named = { ...published("pg_1", "Join address"), seat: SEATS.imp.id, daemon: "dmn_test" };
  await signedIn([named, published("pg_2", "Older page")]);
  Object.assign(app.hostedPages, { open: { page: "pg_1", title: "Join address", url: "https://pages.invalid/s/1/sig/pg_1/index.html", load: 1 } });
  const reader = await screen.findByRole("dialog", { name: "Join address" });
  fireEvent.click(within(reader).getByRole("button", { name: "More" }));
  fireEvent.click(await within(reader).findByRole("menuitem", { name: "Open seat" }));
  await until(() => app.selectedSession === SEATS.imp.id, "the publishing seat");
  await until(() => !screen.queryByRole("dialog", { name: "Join address" }), "the reader to close");

  Object.assign(app.hostedPages, { open: { page: "pg_2", title: "Older page", url: "https://pages.invalid/s/2/sig/pg_2/index.html", load: 2 } });
  const older = await screen.findByRole("dialog", { name: "Older page" });
  fireEvent.click(within(older).getByRole("button", { name: "More" }));
  await within(older).findByRole("menu");
  expect(within(older).queryByRole("menuitem", { name: "Open seat" }), "no publisher named").toBeNull();
}, 30_000);
