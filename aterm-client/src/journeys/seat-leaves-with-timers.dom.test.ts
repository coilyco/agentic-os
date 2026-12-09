// COI-3524: a seat that leaves while its card timers are pending raises no page error.
import { afterEach, expect, it, vi } from "vitest";
import { ACCENT, ClaudeAsk } from "../../testbed/scenes.ts";
import { loadSessions } from "../../testbed/mock-daemon.ts";
import { card, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

it("lets a native card go away, then its seat leave, and the forget timer fire quietly", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  const errors: string[] = [];
  const onError = (event: ErrorEvent) => errors.push(event.message);
  window.addEventListener("error", onError);
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
  await until(card, "the card");
  // The dialog leaves the screen. The card hides, then a 5 second forget timer starts.
  bed.mock.setScene(SEATS.imp.id, { render: () => [] });
  await until(() => !card(), "the card to hide");
  const rest = loadSessions().filter((seat) => seat.name !== SEATS.imp.id);
  bed.mock.push({ type: "sessions", sessions: rest.map(({ scene: _scene, ...view }) => view), terminals: [] });
  for (let spent = 0; spent < 7; spent++) {
    await vi.advanceTimersByTimeAsync(1000);
    await new Promise((r) => setTimeout(r, 15));
  }
  window.removeEventListener("error", onError);
  expect(errors, "page errors after the seat left").toEqual([]);
});
