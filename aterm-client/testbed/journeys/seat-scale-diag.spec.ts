// Temporary (COI-4365): long tasks for main and #657, alternating. Never merged.
import { test } from "@playwright/test";
import { longTasksWhileUsed } from "../scale/measure.ts";

test.beforeEach(({}, info) => test.skip(info.project.name !== "desktop-1440", "desktop only"));

const sides = [["main", "dist-main"], ["pr657", "dist"]] as const;
const runs = [
  ...Array.from({ length: 12 }, () => 0).flatMap(() => sides.map(([side, dist]) => ({ side, dist, planted: 0 }))),
  ...[120, 120].map((planted) => ({ side: "pr657", dist: "dist", planted })),
];
runs.forEach((run, at) => {
  test(`diag ${at} ${run.side} planted ${run.planted}`, async ({ browser }) => {
    test.setTimeout(180_000);
    const seen = await longTasksWhileUsed(100, browser, run.planted, run.dist);
    console.log(`DIAG phase=${process.env.PHASE} side=${run.side} planted=${run.planted} observer=${seen.longestMs} wall=${seen.wallTop[0]} cpu=${seen.cpuTop[0]} wallOver100=${seen.over100} cpuOver100=${seen.cpuOver100}`);
  });
});
