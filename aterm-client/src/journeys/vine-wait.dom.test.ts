// Journey: the vine is the loading signal (COI-4104). It grows while the client waits on
// the link, and stops when the wait ends. A still vine means "done waiting".
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { pause, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
});
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

/** Moves fake time a second at a time until `done`, under every client timeout. */
async function advanceUntil(ms: number, done: () => unknown): Promise<boolean> {
  for (let left = ms; left > 0; left -= 1000) {
    await vi.advanceTimersByTimeAsync(1000);
    await pause(15);
    if (done()) return true;
  }
  return false;
}

const attaches = () => bed.mock.heard.filter((type) => type === "roster").length;
const banner = () => document.querySelector(".link .vine");

/** The page asks for motion, or for none: the vine reads this when it mounts. */
const motion = (reduce: boolean) => {
  const was = window.matchMedia;
  vi.stubGlobal("matchMedia", (query: string) => (query.includes("prefers-reduced-motion") ? { matches: reduce, media: query, addEventListener() {}, removeEventListener() {} } : was(query)));
};

it("a lost link grows the vine under the banner, and it goes when the link is back", async () => {
  bed = await startBed({ device: "phone" });
  motion(false);
  await bed.openSeat(SEATS.imp);
  const before = attaches();
  bed.mock.dials("refuse");
  bed.mock.dropClients();
  expect(await advanceUntil(20_000, banner)).toBe(true);
  expect(banner()!.classList.contains("growing")).toBe(true);
  bed.mock.dials("ok");
  expect(await advanceUntil(120_000, () => attaches() > before)).toBe(true);
  await until(() => !banner(), "the banner's vine to go");
  expect(document.querySelector(".vine.growing")).toBeNull();
}, 30_000);

it("with reduced motion the vine is there and still", async () => {
  bed = await startBed({ device: "phone" });
  motion(true);
  await bed.openSeat(SEATS.imp);
  bed.mock.dials("refuse");
  bed.mock.dropClients();
  expect(await advanceUntil(20_000, banner)).toBe(true);
  expect(banner()!.classList.contains("growing")).toBe(false);
}, 30_000);
