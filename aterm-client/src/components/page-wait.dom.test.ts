// What a page link says when no machine opened it (COI-5509, COI-6420): a locked machine
// is offered the unlock, and one that said no is not blamed as silent.
import { mount, tick, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import PageWait from "./PageWait.svelte";
import { app } from "../lib/app.svelte";
import { pageWait } from "../lib/push.svelte";

// Importing the app checks its hosts, which would dial a real daemon.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as never;
  globalThis.WebSocket = class {
    addEventListener() {}
    send() {}
    close() {}
  } as never;
});

const PAGE = `pg_${"a".repeat(20)}`;
let view: ReturnType<typeof mount> | undefined;

afterEach(() => {
  if (view) void unmount(view);
  view = undefined;
  document.body.innerHTML = "";
  Object.assign(pageWait, { page: null, host: null, found: null, missing: null, locked: [], answered: 0, removed: false, quiet: false });
});

async function wait(state: Partial<typeof pageWait>): Promise<HTMLElement> {
  Object.assign(app.hostedPages, { configured: true });
  Object.assign(app.accounts, { status: "signed-in", checking: false });
  Object.assign(pageWait, { page: PAGE, ...state });
  view = mount(PageWait, { target: document.body });
  await tick();
  return document.body;
}
const buttons = (): string[] => [...document.body.querySelectorAll("button")].map((button) => button.textContent?.trim() ?? "");

it("offers the passkey for a machine that refused, and does not call it silent", async () => {
  const body = await wait({ missing: [], locked: ["ser8"], answered: 0 });
  expect(body.querySelector("p")?.textContent).toBe("ser8 will only say whether it keeps this page once this device is unlocked with a passkey.");
  expect(buttons()).toEqual(["Unlock with a passkey", "Not now"]);
});

it("says no machine that answered keeps it, and blames only the silent for the rest", async () => {
  const body = await wait({ missing: ["steamdeck"], locked: [], answered: 1 });
  expect(body.querySelector("p")?.textContent).toBe("No machine that answered keeps this page. steamdeck could not say whether it keeps it.");
  expect(buttons(), "nothing an unlock would change").toEqual(["Not now"]);
});

it("says plainly that nobody holds it when every machine answered no", async () => {
  const body = await wait({ missing: [], locked: [], answered: 2 });
  expect(body.querySelector("p")?.textContent).toBe("No machine that answered keeps this page.");
});
