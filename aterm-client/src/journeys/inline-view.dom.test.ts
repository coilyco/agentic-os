// COI-3854: a seat's MCP App opens under the transcript step that produced it, and the
// side panel does not show it twice. The app's own engine (sandboxed iframe, postMessage)
// is jsdom's stand-in here, so this checks where it sits, not what it draws.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import "./bed.ts"; // its stubs shut every way out but a mock daemon, which this test never dials
import InlineView from "../components/InlineView.svelte";
import Transcript from "../components/Transcript.svelte";
import ViewsPanel from "../components/ViewsPanel.svelte";
import { app } from "../lib/app.svelte";
import { isInline, showInline } from "../lib/inline-views.svelte";
import type { View } from "../lib/mcp-apps";
import type { Session, TranscriptChannel } from "../lib/protocol";
import type { TranscriptItem } from "../lib/transcript";

// jsdom has neither. AppView asks if the pointer is coarse, the vines watch their size.
vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));

let mounted: ReturnType<typeof mount> | undefined;
let target: HTMLElement;
afterEach(() => {
  if (mounted) void unmount(mounted);
  mounted = undefined;
  target?.remove();
  app.views = {};
  app.connection = null;
  showInline("s1", []);
});

const view: View = { id: "v1", session: "s1", server: "chart", tool: "show", resourceUri: "ui://chart", html: "<p>chart</p>", toolInput: {} };
const open = (component: typeof InlineView | typeof ViewsPanel, props: Record<string, unknown>): void => {
  target = document.body.appendChild(document.createElement("div"));
  mounted = mount(component as typeof InlineView, { target, props: props as { view: View } });
  flushSync();
};
// Reading, drawing and the app's code load in turn, so wait for the thing itself.
const until = async (found: () => unknown): Promise<void> => {
  for (let tries = 0; tries < 100 && !found(); tries++) await new Promise((done) => setTimeout(done, 20));
  await tick();
};

it("says it is opening, then mounts the app's frame where the step is", async () => {
  open(InlineView, { view });
  expect(target.textContent).toContain("Opening the view");
  await until(() => target.querySelector("iframe"));
  expect(target.querySelector("iframe")).not.toBeNull();
});

it("the side panel says where the view is rather than showing it again", async () => {
  app.views = { v1: view };
  // A host that forwards views has the channel. Nothing here calls it.
  app.connection = { views: {} } as unknown as typeof app.connection;
  showInline("s1", ["v1"]);
  open(ViewsPanel, { session: { id: "s1", identity: "Imp-Dragonfly" } as Session });
  await tick();
  expect(target.querySelector("iframe")).toBeNull();
  expect(target.textContent).toContain("open in the transcript");
});

const step = (id: string, name: string): TranscriptItem => ({ id, kind: "tool", at: 1000, tool: { name, class: "mcp", summary: `Called ${name}`, ok: true } });

function transcript(items: TranscriptItem[], session = "s1"): void {
  const channel: TranscriptChannel = { read: async () => ({ session, reader: "claude", items, cursor: "c1", more: false, updatedAt: 1000 }) };
  target = document.body.appendChild(document.createElement("div"));
  mounted = mount(Transcript, {
    target,
    props: { channel, sessionId: session, hostId: "h", restore: false, level: "focus", marker: false, seat: { role: "frontend-eng", identity: "Imp-Dragonfly", color: "#fff" }, colorOf: () => "#fff", onread() {}, onrefused() {}, onmedia() {} },
  });
}

it("opens the app under the step that called its tool and not another, and tells the panel", async () => {
  app.views = { v1: view };
  transcript([step("a", "Bash"), step("b", "mcp__chart__show"), step("c", "mcp__chart__edit")]);
  const rows = (id: string) => target.querySelector(`[data-row="${id}"]`);
  await until(() => rows("c") && rows("b")?.querySelector("iframe"));
  expect(rows("b")?.querySelector("iframe")).not.toBeNull();
  expect(rows("a")?.querySelector("iframe") ?? null).toBeNull();
  expect(rows("c")?.querySelector("iframe") ?? null).toBeNull();
  // The panel is told, and told again when this goes.
  expect(isInline("s1", "v1")).toBe(true);
  void unmount(mounted!);
  mounted = undefined;
  await tick();
  expect(isInline("s1", "v1")).toBe(false);
});
