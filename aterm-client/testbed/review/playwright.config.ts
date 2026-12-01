// Not the gate. The visual review pass (COI-4128): every state at phone, tablet and
// desktop widths, shot for a person to look at. Walkthrough: the review-pass reference.
import { defineConfig, devices } from "@playwright/test";

const common = { serviceWorkers: "block" as const, colorScheme: "dark" as const, reducedMotion: "reduce" as const };

export default defineConfig({
  testDir: ".",
  testMatch: "states.spec.ts",
  outputDir: "out/results",
  fullyParallel: true,
  retries: 1,
  reporter: [["list"]],
  use: { ...common, trace: "off", screenshot: "off" },
  // Tablet takes the desktop layout above 720px, with a coarse pointer, as an iPad does.
  projects: [
    { name: "phone-390", metadata: { kind: "phone", width: 390 }, use: { ...devices["Pixel 7"], viewport: { width: 390, height: 844 } } },
    { name: "tablet-820", metadata: { kind: "desktop", width: 820 }, use: { ...devices["Desktop Chrome"], viewport: { width: 820, height: 1180 }, hasTouch: true, isMobile: true } },
    { name: "desktop-1440", metadata: { kind: "desktop", width: 1440 }, use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } },
  ],
});
