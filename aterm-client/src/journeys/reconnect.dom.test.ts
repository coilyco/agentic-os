// A phone loses the daemon and gets it back with no tap (COI-3352), one test per way the
// link was cut, on a faked clock so minutes cost seconds.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
beforeEach(async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  bed = await startBed({ device: "phone" });
});
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

/** Moves fake time a second at a time until `done`. A second is under every client
 * timeout, and each step lets the page hear replies that arrive in real time. */
async function advanceUntil(ms: number, done?: () => unknown): Promise<boolean> {
  for (let left = ms; left > 0; left -= 1000) {
    await vi.advanceTimersByTimeAsync(1000);
    // A reply travels in real time, and a loaded runner can take longer than one beat.
    for (let beat = 0; beat < (done ? 20 : 1); beat++) {
      await pause(15);
      if (done?.()) return true;
    }
  }
  return false;
}

/** The page is backgrounded or comes back, as a phone does when it locks and wakes. */
function visibility(state: "hidden" | "visible"): void {
  Object.defineProperty(document, "visibilityState", { value: state, configurable: true });
  document.dispatchEvent(new Event("visibilitychange"));
}

/** Times the client attached: it asks for the roster on every welcome. */
const attaches = () => bed.mock.heard.filter((type) => type === "roster").length;
const reconnecting = () => screen.queryByText(/is reconnecting/);
const listed = () => bed.entry(SEATS.imp);
const heading = (name: RegExp) => until(() => screen.queryByRole("heading", { name }), `a heading reading ${name}`);

async function attached(): Promise<number> {
  await bed.openSeat(SEATS.imp);
  await until(() => attaches() > 0, "the first attach");
  return attaches();
}

it("rides out a daemon restart of a minute and a half", async () => {
  const before = await attached();
  bed.mock.dials("refuse");
  bed.mock.dropClients();
  await advanceUntil(90 * 1000);
  expect(attaches()).toBe(before);
  bed.mock.dials("ok");
  // The wait has grown by now, so a restart this long needs the next try, not the first.
  expect(await advanceUntil(120 * 1000, () => attaches() > before)).toBe(true);
  await until(() => !reconnecting(), "the reconnecting line to go");
}, 30_000);

it("notices a socket that goes silent without closing, and redials", async () => {
  const before = await attached();
  // The phone slept, or moved from wifi to cellular. No close ever arrives.
  bed.mock.silenceClients();
  expect(await advanceUntil(90 * 1000, () => attaches() > before), "the client never noticed the link was dead").toBe(true);
  await until(() => !reconnecting(), "the reconnecting line to go");
}, 30_000);

it("tests a link that died while the page was away, when it comes back", async () => {
  const before = await attached();
  visibility("hidden");
  bed.mock.silenceClients();
  // A background page's timers are frozen, so hours pass with no probe and no close.
  vi.setSystemTime(Date.now() + 3 * 60 * 60 * 1000);
  visibility("visible");
  expect(await advanceUntil(30 * 1000, () => attaches() > before), "opening the page did not test the link").toBe(true);
}, 30_000);

it("drops a dial that hangs for a fresh one when the page comes back", async () => {
  const before = await attached();
  const dialled = bed.mock.dialCount();
  bed.mock.dials("hang");
  bed.mock.dropClients();
  expect(await advanceUntil(3 * 1000, () => bed.mock.dialCount() > dialled), "no redial went out").toBe(true);
  const hung = bed.mock.dialCount();
  bed.mock.dials("ok");
  // A wake leaves a dial that has only just gone out alone.
  await advanceUntil(2 * 1000);
  visibility("hidden");
  visibility("visible");
  // Well under the ten seconds a hung dial waits before it gives up by itself. Only the
  // dial is timed: the attach after it takes as long as a loaded runner takes.
  expect(await advanceUntil(4 * 1000, () => bed.mock.dialCount() > hung), "a dial already out blocked the one the return asked for").toBe(true);
  await until(() => attaches() > before, "the attach on the fresh dial");
}, 30_000);

it("attaches on its own when a daemon unreachable at load comes up", async () => {
  bed.mock.dials("refuse");
  await bed.load();
  fireEvent.click(await bed.host());
  await heading(/is not answering/);
  bed.mock.dials("ok");
  await advanceUntil(150 * 1000, listed);
  expect(listed(), "the host stayed unreachable until someone pressed Retry").toBeTruthy();
}, 30_000);

// Kai's cold start (COI-3352): one failed first dial stranded the page until Retry.
it("attaches within the first backoff when a cold start's first dial fails", async () => {
  bed.mock.refuseNext(1);
  await bed.load();
  fireEvent.click(await bed.host());
  // The first wait is 1 s, spread 20%. Three seconds covers it and the handshake.
  expect(await advanceUntil(3000, listed), "one failed first dial stranded the page until Retry").toBe(true);
}, 30_000);

// COI-3352, found on the emulator: a launch has the host remembered and no tap.
it("attaches with no tap when the remembered host is down at launch and comes up", async () => {
  localStorage.setItem("aterm.last-open.v1", JSON.stringify({ host: "local" }));
  bed.mock.dials("refuse");
  await bed.load();
  await heading(/is not answering/);
  bed.mock.dials("ok");
  expect(await advanceUntil(150 * 1000, listed), "the host stayed unattached until a tap").toBe(true);
}, 30_000);

it("attaches on its own when the dial after a good page-load probe fails", async () => {
  await bed.load();
  const host = await bed.host();
  await until(() => host.textContent?.includes("running"), "the probe to answer");
  bed.mock.refuseNext(1);
  fireEvent.click(host);
  expect(await advanceUntil(3000, listed), "a failed attach dial took the closed path and never redialed").toBe(true);
}, 30_000);

it("rests after an hour with no answer, and dials at once when opened again", async () => {
  const before = await attached();
  bed.mock.dials("refuse");
  bed.mock.dropClients();
  // Minute steps are safe: an unanswered dial ends on its own ten second timer.
  for (let spent = 0; spent < 65; spent++) {
    await vi.advanceTimersByTimeAsync(60_000);
    await pause(5);
  }
  const banner = () => screen.queryAllByRole("status").some((each) => each.textContent?.includes("stopped answering"));
  await until(banner, "the banner");
  // Nothing is scheduled now: another hour of fake time dials nothing (COI-3842).
  const dials = bed.mock.dialCount();
  for (let spent = 0; spent < 60; spent++) {
    await vi.advanceTimersByTimeAsync(60_000);
    await pause(5);
  }
  expect(bed.mock.dialCount()).toBe(dials);
  bed.mock.dials("ok");
  visibility("hidden");
  visibility("visible");
  await until(() => attaches() > before, "a dial when the page was opened");
  await until(() => !banner(), "the banner to go");
}, 60_000);
