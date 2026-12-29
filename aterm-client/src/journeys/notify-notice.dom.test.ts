// A notify the system shows no notice for is still said on the page, so a client
// that took it is never silent (COI-6377).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import "./bed.ts"; // its stubs shut every way out but a mock daemon, which this test never dials
import SeatToast from "../components/SeatToast.svelte";
import { app } from "../lib/app.svelte";
import { handleNotify } from "../lib/push.svelte";
import type { Notify } from "../lib/protocol";

vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));

let seq = 0;
const note = (): Notify => ({ id: `n${++seq}`, session: "s1", role: "prod-director", identity: "Calm Griffin", title: "Voyagers of Nera", body: "Tailscale join address", at: Date.now() });
let mounted: ReturnType<typeof mount> | undefined;
let target: HTMLElement;

beforeEach(() => {
  app.noticeToast = null;
  app.alerts.sound = false;
  app.selectedSession = null;
  vi.spyOn(document, "hasFocus").mockReturnValue(false);
});
afterEach(() => {
  if (mounted) void unmount(mounted);
  mounted = undefined;
  target?.remove();
  vi.unstubAllGlobals();
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
});

function show(): void {
  target = document.body.appendChild(document.createElement("div"));
  mounted = mount(SeatToast, { target });
  flushSync();
}

it("shows the title and body on the page when notifications are not allowed", async () => {
  vi.stubGlobal("Notification", Object.assign(function () {}, { permission: "denied" }));
  show();
  await handleNotify(note());
  await tick();
  expect(target.textContent).toContain("Voyagers of Nera: Tailscale join address");
  expect(target.querySelector("button[aria-label^='Open']")).not.toBeNull();
});

it("leaves the page quiet when the system showed the notice", async () => {
  vi.stubGlobal("Notification", Object.assign(function () {}, { permission: "granted" }));
  show();
  await handleNotify(note());
  await tick();
  expect(app.noticeToast).toBeNull();
  expect(target.textContent).not.toContain("Voyagers of Nera");
});

it("says it once per id", async () => {
  vi.stubGlobal("Notification", Object.assign(function () {}, { permission: "denied" }));
  show();
  const same = note();
  await handleNotify(same);
  await tick();
  app.noticeToast = null;
  await handleNotify(same);
  expect(app.noticeToast).toBeNull();
});
