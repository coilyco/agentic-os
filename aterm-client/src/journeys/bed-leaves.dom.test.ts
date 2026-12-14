// COI-4841: the app keeps timers, listeners and sockets at module level, so a page the
// bed leaves must be ended by the bed, or it runs on beside the next test's page.
import { expect, it, vi } from "vitest";
import { pause, SEATS, startBed } from "./bed.ts";

it("a page the bed has left dials nothing more", async () => {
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
});
