// @vitest-environment jsdom
import { afterEach, beforeEach, expect, test, vi } from "vitest";

const scope = globalThis as unknown as { __TAURI__?: unknown };
const calls: string[] = [];

function app(answer: (command: string) => unknown): void {
  scope.__TAURI__ = {
    core: {
      invoke: async (command: string) => {
        calls.push(command);
        return answer(command);
      },
    },
  };
}
const windows = (): void => app((command) => (command.endsWith("is_enabled") ? false : null));

// A fresh module is a fresh start of the app over the same stored answer.
async function start(): Promise<typeof import("./open-at-login.svelte")> {
  vi.resetModules();
  const loaded = await import("./open-at-login.svelte");
  await loaded.loadOpenAtLogin();
  return loaded;
}

beforeEach(() => {
  calls.length = 0;
  localStorage.clear();
});
afterEach(() => {
  delete scope.__TAURI__;
});

test("offers nothing in a browser or in an app with no autostart plugin", async () => {
  expect((await start()).openAtLogin.available).toBe(false);
  app(() => {
    throw new Error("plugin autostart not found");
  });
  const { openAtLogin } = await start();
  expect(openAtLogin.available).toBe(false);
  expect(openAtLogin.ask).toBe(false);
});

test("asks once, and enables only when the person says so", async () => {
  windows();
  const first = await start();
  expect(first.openAtLogin.ask).toBe(true);
  expect(calls).toEqual(["plugin:autostart|is_enabled"]);
  await first.setOpenAtLogin(true);
  expect(calls.at(-1)).toBe("plugin:autostart|enable");
  expect(first.openAtLogin.on).toBe(true);
  expect((await start()).openAtLogin.ask).toBe(false);
});

test("Not now changes nothing and is not asked again", async () => {
  windows();
  (await start()).declineOpenAtLogin();
  expect((await start()).openAtLogin.ask).toBe(false);
  expect(calls.every((command) => command.endsWith("is_enabled"))).toBe(true);
});

test("a refused change leaves the switch as it was and the question open", async () => {
  app((command) => {
    if (command.endsWith("enable")) throw new Error("access denied");
    return false;
  });
  const { openAtLogin, setOpenAtLogin } = await start();
  await setOpenAtLogin(true);
  expect(openAtLogin).toMatchObject({ on: false, ask: true, failed: true });
});
