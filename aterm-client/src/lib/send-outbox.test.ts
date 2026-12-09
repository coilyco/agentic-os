import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flushHeld, later, resend } from "./send-outbox";

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  // Each test's steps expire, so none carries into the next.
  vi.advanceTimersByTime(11 * 60_000);
  vi.useRealTimers();
});

it("holds a due step until the link can type, then runs it once", () => {
  let linked = false;
  const run = vi.fn();
  later("a", run, 300, () => linked);
  vi.advanceTimersByTime(1000);
  expect(run).not.toHaveBeenCalled();
  linked = true;
  flushHeld();
  flushHeld();
  expect(run).toHaveBeenCalledTimes(1);
});

it("does not run a step before it is due, whatever wakes the page", () => {
  const run = vi.fn();
  later("b", run, 300, () => true);
  flushHeld();
  expect(run).not.toHaveBeenCalled();
  vi.advanceTimersByTime(300);
  expect(run).toHaveBeenCalledTimes(1);
});

it("sends a final Enter again when its link died unconfirmed, and not one confirmed before that", () => {
  const enter = vi.fn();
  const paste = vi.fn();
  later("c", paste, 100, () => true);
  later("c", enter, 300, () => true, true);
  vi.advanceTimersByTime(300);
  expect([paste.mock.calls.length, enter.mock.calls.length]).toEqual([1, 1]);
  resend("c", Date.now() - 1000);
  expect([paste.mock.calls.length, enter.mock.calls.length], "only the Enter goes again").toEqual([1, 2]);
  resend("c", Date.now() + 1000);
  expect(enter, "an Enter sent before the lost input is settled").toHaveBeenCalledTimes(2);
});

it("lets a step go after ten minutes with no link", () => {
  const run = vi.fn();
  later("d", run, 300, () => false);
  vi.advanceTimersByTime(11 * 60_000);
  flushHeld();
  expect(run).not.toHaveBeenCalled();
});

it("keeps looking for the link once due, with nothing to wake it", () => {
  let linked = false;
  const run = vi.fn();
  later("e", run, 300, () => linked);
  vi.advanceTimersByTime(2000);
  expect(run).not.toHaveBeenCalled();
  linked = true;
  vi.advanceTimersByTime(600);
  expect(run).toHaveBeenCalledTimes(1);
});

it("runs a step whose timer fired ahead of the clock", () => {
  const run = vi.fn();
  later("f", run, 300, () => true);
  // The clock reads 1 ms short of due when the timer's callback arrives.
  vi.setSystemTime(Date.now() - 1);
  vi.advanceTimersByTime(300);
  expect(run).not.toHaveBeenCalled();
  vi.advanceTimersByTime(5);
  expect(run).toHaveBeenCalledTimes(1);
});
