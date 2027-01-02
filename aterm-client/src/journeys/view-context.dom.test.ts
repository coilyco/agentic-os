// What an inline view is told about its host: the theme Settings picked, and how wide
// its frame is, kept current as either moves (COI-6374). The bridge is a recorder here,
// because jsdom runs no script inside a sandboxed frame to receive the messages.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import "./bed.ts"; // its stubs shut every way out but a mock daemon, which this test never dials

const sent = vi.hoisted(() => ({ initial: undefined as Record<string, unknown> | undefined, patches: [] as Record<string, unknown>[] }));

vi.mock("../lib/mcp-apps", async (original) => ({
  ...(await original<typeof import("../lib/mcp-apps")>()),
  AppBridgeHandshakeBuffer: class {
    started = true;
    constructor(_handlers: unknown, context: Record<string, unknown>) {
      sent.initial = context;
    }
    connect = async () => {};
    setInput = () => {};
    setResult = () => {};
    cancel = () => {};
    teardown = async () => {};
    close = async () => {};
    updateContext = (patch: Record<string, unknown>) => void sent.patches.push(patch);
  },
}));

import AppView from "../components/AppView.svelte";
import { setThemeChoice } from "../lib/theme.svelte";
import type { View } from "../lib/mcp-apps";

let resize: (() => void) | undefined;
vi.stubGlobal("ResizeObserver", class { constructor(call: () => void) { resize = call; } observe() {} unobserve() {} disconnect() {} });
vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));

let width = 340;
Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => width });

let mounted: ReturnType<typeof mount> | undefined;
let target: HTMLElement;
beforeEach(() => {
  sent.initial = undefined;
  sent.patches = [];
  width = 340;
  setThemeChoice("dark");
});
afterEach(() => {
  if (mounted) void unmount(mounted);
  mounted = undefined;
  target?.remove();
});

const view: View = { id: "v1", session: "s1", server: "treehouse", tool: "show_chart", resourceUri: "ui://treehouse/chart", html: "<p>chart</p>", toolInput: {} };
function open(): void {
  target = document.body.appendChild(document.createElement("div"));
  mounted = mount(AppView, { target, props: { view } });
  flushSync();
}
const last = (key: string) => [...sent.patches].reverse().find((patch) => key in patch)?.[key];

it("starts with the theme Settings picked, light as well as dark", () => {
  setThemeChoice("light");
  open();
  expect(sent.initial?.theme).toBe("light");
});

it("tells the view when Settings flips the theme under it", async () => {
  open();
  expect(sent.initial?.theme).toBe("dark");
  setThemeChoice("light");
  await tick();
  expect(last("theme")).toBe("light");
});

it("tells the view its width at open and again when the frame moves", () => {
  open();
  expect(sent.initial?.containerDimensions).toEqual({ maxHeight: 640, width: 340 });
  width = 520;
  resize?.();
  expect(last("containerDimensions")).toEqual({ maxHeight: 640, width: 520 });
});

it("gives the view a fixed height and the new width in full screen", () => {
  open();
  const full = [...target.querySelectorAll("button")].find((button) => button.textContent === "Full screen")!;
  full.click();
  flushSync();
  expect(last("displayMode")).toBe("fullscreen");
  expect(last("containerDimensions")).toMatchObject({ width: 340, height: expect.any(Number) });
});
