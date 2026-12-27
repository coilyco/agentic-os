import { execSync } from "node:child_process";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";
import { appShell, osChrome } from "./pwa-plugin.ts";
import { gzipTwins } from "./compress-plugin.ts";
import { stampTime } from "./src/lib/build-stamp.ts";

const env = (globalThis as { process?: { env: Record<string, string | undefined> } }).process?.env ?? {};

// The short sha a feedback record names, so a screenshot says which build it shows.
function buildStamp(): string {
  // The test bed pins it, so the stamp in its screenshots never changes.
  if (env.ATERM_BUILD) return env.ATERM_BUILD;
  if (env.GITHUB_SHA) return env.GITHUB_SHA.slice(0, 7);
  try {
    return execSync("git rev-parse --short HEAD", { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim() || "dev";
  } catch {
    return "dev";
  }
}

// When the client's commit was made, so the stamp dates the build.
function buildTime(): string {
  if (env.ATERM_BUILD_TIME !== undefined) return env.ATERM_BUILD_TIME;
  try {
    return execSync(`git log -1 --format=%cI ${env.GITHUB_SHA ?? "HEAD"}`, { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim();
  } catch {
    return "";
  }
}

export default defineConfig({
  define: { __ATERM_BUILD__: JSON.stringify(buildStamp()), __ATERM_BUILD_TIME__: JSON.stringify(stampTime(buildTime())) },
  // coilyco.dev serves the client under /aterm/, the daemon serves it at /.
  base: env.ATERM_CLIENT_BASE ?? "/",
  plugins: [svelte(), osChrome(), appShell(), gzipTwins()],
  server: { port: 5173, strictPort: true },
  test: {
    // Vitest blanks a CSS import, raw ones too, and artifact-pages.ts reads two raw.
    css: { include: [/\.css\?raw$/] },
    projects: [
      { extends: true, test: { name: "unit", include: ["src/**/*.test.ts"], exclude: ["src/**/*.dom.test.ts"] } },
      // The whole app in jsdom. Svelte mounts only from its browser build.
      { extends: true, resolve: { conditions: ["browser"] }, test: { name: "app", include: ["src/**/*.dom.test.ts"], environment: "jsdom", testTimeout: 20_000 } },
      // The bad-network lane starts a real daemon, so only its just verb asks (COI-5890).
      ...(process.env.ATERM_BADNET
        ? [{ extends: true, resolve: { conditions: ["browser"] }, test: { name: "badnet", include: ["src/badnet/lane.ts"], environment: "jsdom", fileParallelism: false } }]
        : []),
    ],
  },
});
