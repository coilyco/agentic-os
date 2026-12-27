// a stopped bed leaves no app listener behind to write into the next test.
import { expect, it, vi } from "vitest";
import { pause, SEATS, startBed } from "./bed.ts";

it("a popstate that arrives after stop writes nothing, because the app's listener is gone", async () => {
  const bed = await startBed();
  // With a seat open, the app's popstate handler would store the host as last open.
  await bed.openSeat(SEATS.imp);
  await bed.stop();
  localStorage.clear();
  window.dispatchEvent(new PopStateEvent("popstate", { state: null }));
  expect(localStorage.getItem("aterm.last-open.v1")).toBeNull();
});

it("no interval the app started is still running after stop (COI-4826)", async () => {
  const bed = await startBed();
  const started = vi.spyOn(globalThis, "setInterval");
  const cleared = vi.spyOn(globalThis, "clearInterval");
  await bed.openSeat(SEATS.imp);
  await bed.stop();
  const running = started.mock.results.map((result) => result.value);
  expect(running.length).toBeGreaterThan(0);
  expect(cleared.mock.calls.map(([id]) => id)).toEqual(expect.arrayContaining(running));
  vi.restoreAllMocks();
});

it("a page the bed has left dials nothing more (COI-4841)", async () => {
  const left = await startBed();
  await left.openSeat(SEATS.imp);
  const dialled: string[] = [];
  const Real = globalThis.WebSocket;
  vi.stubGlobal(
    "WebSocket",
    class extends Real {
      constructor(address: string | URL, protocols?: string | string[]) {
        dialled.push(String(address));
        super(address, protocols);
      }
    },
  );
  await left.stop();
  // What wakes a live page to redial at once, and then past the first backoff.
  window.dispatchEvent(new Event("online"));
  document.dispatchEvent(new Event("visibilitychange"));
  await pause(2500);
  expect(dialled).toEqual([]);
  vi.stubGlobal("WebSocket", Real);
});
