// The aterm client test bed: journeys against a mock daemon, desktop and phone.
// Walkthrough: the aterm-client skill's testbed reference.
import { readdirSync, readFileSync } from "node:fs";
import { defineConfig, devices } from "@playwright/test";

const landscape = /landscape\.spec\.ts/;
const common = { serviceWorkers: "block" as const, colorScheme: "dark" as const, reducedMotion: "reduce" as const };
// ATERM_TESTBED_SET=pr is the pull-request set (COI-4047). Weekly runs take all.
const PR_SET = new Set(["desktop-1440", "android", "phone-320", "iphone-landscape", "android-landscape"]);
const prOnly = process.env.ATERM_TESTBED_SET === "pr";

// ATERM_TESTBED_LANE=visual|behavior splits the bed (COI-4175). A journey is visual if a
// bed.step line lacks `compare: false`, read from source. See the testbed reference.
const journeys = "testbed/journeys";
const visual = readdirSync(journeys).filter(
  (file) => file.endsWith(".spec.ts") && readFileSync(`${journeys}/${file}`, "utf8").split("\n").some((line) => /\bbed\.step\(/.test(line) && !line.includes("compare: false")),
);
const lane = process.env.ATERM_TESTBED_LANE;
if (lane && lane !== "visual" && lane !== "behavior") throw new Error(`ATERM_TESTBED_LANE must be visual or behavior, got ${lane}`);
const named = (files: string[]) => new RegExp(`(^|/)(${files.map((file) => file.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|")})$`);
const laneIgnore = lane === "visual" ? [named(readdirSync(journeys).filter((file) => file.endsWith(".spec.ts") && !visual.includes(file)))] : lane === "behavior" ? [named(visual)] : [];

export default defineConfig({
  testDir: "testbed/journeys",
  outputDir: "testbed/out/results",
  // Baselines are per platform: a font rasterises differently on macOS and Linux.
  snapshotPathTemplate: "testbed/baselines/{platform}/{projectName}/{testFileName}/{testName}/{arg}{ext}",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  // Four browsers fit a 4 vCPU runner. A broken build stops at ten failures, except the
  // visual lane, whose proposed baselines must cover every shot that moved.
  workers: process.env.CI ? 4 : undefined,
  maxFailures: process.env.CI && lane !== "visual" ? 10 : 0,
  reporter: [["list"], ["html", { outputFolder: "testbed/out/report", open: "never" }]],
  expect: { toHaveScreenshot: { maxDiffPixelRatio: 0.002, animations: "disabled", caret: "hide" } },
  // Locally the first run writes baselines. In CI a missing baseline fails.
  updateSnapshots: process.env.CI ? "none" : "missing",
  use: { ...common, trace: "retain-on-failure", screenshot: "only-on-failure" },
  projects: [
    { name: "desktop-1440", metadata: { kind: "desktop" }, testIgnore: [landscape, ...laneIgnore], use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } },
    { name: "desktop-1920", metadata: { kind: "desktop" }, testIgnore: [landscape, ...laneIgnore], use: { ...devices["Desktop Chrome"], viewport: { width: 1920, height: 1080 } } },
    // iPhone-class runs WebKit, which is Safari's engine. Android-class runs Chromium.
    { name: "iphone", metadata: { kind: "phone" }, testIgnore: [landscape, ...laneIgnore], use: { ...devices["iPhone 15"] } },
    { name: "android", metadata: { kind: "phone" }, testIgnore: [landscape, ...laneIgnore], use: { ...devices["Pixel 7"] } },
    { name: "phone-320", metadata: { kind: "phone" }, testIgnore: [landscape, ...laneIgnore], use: { ...devices["Pixel 7"], viewport: { width: 320, height: 640 } } },
    // Landscape runs only landscape.spec.ts. Height is the scarce dimension there.
    { name: "iphone-landscape", metadata: { kind: "landscape" }, testMatch: landscape, testIgnore: laneIgnore, use: { ...devices["iPhone 15"], viewport: { width: 844, height: 390 } } },
    { name: "android-landscape", metadata: { kind: "landscape" }, testMatch: landscape, testIgnore: laneIgnore, use: { ...devices["Pixel 7"], viewport: { width: 740, height: 360 } } },
  ].filter((project) => !prOnly || PR_SET.has(project.name)),
});
