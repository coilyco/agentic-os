// @vitest-environment jsdom
import { afterEach, beforeEach, expect, test, vi } from "vitest";

const sentry = { init: vi.fn(), captureMessage: vi.fn(), close: vi.fn(async () => true), browserTracingIntegration: () => ({}) };
vi.mock("@sentry/svelte", () => sentry);

const DSN = "https://public@example.invalid/1";
const scope = globalThis as unknown as { __TAURI__?: unknown };
let waiting: [string, string] | null = null;
let asked = 0;

// Taking is once, as the shell's command is.
function windows(): void {
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        expect(command).toBe("take_crash_report");
        asked += 1;
        const report = waiting;
        waiting = null;
        return report;
      },
    },
  };
}

async function start(dsn: string | undefined = DSN): Promise<typeof import("./crash-reports.svelte")> {
  vi.resetModules();
  const loaded = await import("./crash-reports.svelte");
  await loaded.loadCrashReports(dsn);
  return loaded;
}

beforeEach(() => {
  localStorage.clear();
  waiting = null;
  asked = 0;
  sentry.init.mockClear();
  sentry.captureMessage.mockClear();
  sentry.close.mockClear();
});
afterEach(() => {
  delete scope.__TAURI__;
});

test("offers nothing without a DSN, in a browser, or in an app without the command", async () => {
  windows();
  expect((await start("")).crashReports.available).toBe(false);
  expect(asked).toBe(0);
  delete scope.__TAURI__;
  expect((await start()).crashReports.available).toBe(false);
  scope.__TAURI__ = {
    core: {
      invoke: async () => {
        throw new Error("command not found");
      },
    },
  };
  expect((await start()).crashReports.available).toBe(false);
});

test("sends nothing before a yes, and never a report from before it", async () => {
  windows();
  waiting = ["panic", "boom"];
  const first = await start();
  expect(first.crashReports).toMatchObject({ ask: true, on: false });
  first.chooseCrashReports(true);
  expect(sentry.init).toHaveBeenCalledOnce();
  expect((await start()).crashReports.ask).toBe(false);
  expect(sentry.captureMessage).not.toHaveBeenCalled();
});

test("after a yes, a waiting panic is fatal and a cut-off run is information", async () => {
  windows();
  localStorage.setItem("aterm.crash-reports.v1", "on");
  waiting = ["panic", "boom"];
  await start();
  expect(sentry.captureMessage).toHaveBeenLastCalledWith("panic: boom", "fatal");
  waiting = ["cut-off", "pid 1 version 1.0.0"];
  await start();
  expect(sentry.captureMessage.mock.calls.at(-1)?.[1]).toMatchObject({ level: "info" });
});

test("a no stays off and is not asked again, and turning it off closes the client", async () => {
  windows();
  waiting = ["panic", "boom"];
  (await start()).chooseCrashReports(false);
  const later = await start();
  expect(later.crashReports).toMatchObject({ ask: false, on: false });
  expect(sentry.init).not.toHaveBeenCalled();
  later.chooseCrashReports(true);
  later.chooseCrashReports(false);
  expect(sentry.close).toHaveBeenCalledOnce();
});
