// COI-3363: the client holds 100 seats. The testbed reference says how.
// A quadratic roster frame is guarded, without timing noise, by app-scale.test.ts.
import { expect, test } from "@playwright/test";
import { longTasksWhileUsed } from "../scale/measure.ts";

test.beforeEach(({}, info) => test.skip(info.project.name !== "desktop-1440", "one desktop size is enough, and it is slow"));

test("100 seats open, switching seats and typing stay under a 100 ms long task", async ({ browser }) => {
  test.setTimeout(120_000);
  const seen = await longTasksWhileUsed(100, browser);
  expect(seen.rows).toBe(100);
  expect(seen.over100, `longest task ${seen.longestMs} ms of CPU`).toBe(0);
});

// The check on the check. 300 ms, so a paused spin on a busy runner is still over 100.
test("a planted long task fails the same measurement", async ({ browser }) => {
  test.setTimeout(120_000);
  const seen = await longTasksWhileUsed(100, browser, 300);
  expect(seen.over100, `longest task ${seen.longestMs} ms of CPU`).toBeGreaterThan(0);
});
