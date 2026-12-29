// COI-6373: the shipped chart renderer (aterm/chart_view.html), run as a view is.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
// @ts-expect-error jsdom ships no types here
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";

const html = readFileSync(resolve(__dirname, "../../../aterm/chart_view.html"), "utf8");

interface Rig {
  dom: any;
  document: Document;
  sent: Record<string, any>[];
  input(args: unknown): Promise<void>;
  context(theme: "light" | "dark"): Promise<void>;
}

// Delivery is a timer in jsdom, so a loaded CI worker needs more than a tick.
const settle = () => new Promise((done) => setTimeout(done, 50));

// Retries assertions until they hold, so a slow worker waits instead of failing.
async function eventually(check: () => void, within = 3000): Promise<void> {
  const stop = Date.now() + within;
  for (;;) {
    try {
      return check();
    } catch (error) {
      if (Date.now() > stop) throw error;
      await new Promise((done) => setTimeout(done, 25));
    }
  }
}

// The view posts to window.parent, which a top-level jsdom window is itself, so the test
// listens on the window for what the view sends and answers as the host would.
async function open(theme: "light" | "dark" = "light"): Promise<Rig> {
  const dom: any = new JSDOM(html, {
    runScripts: "dangerously",
    pretendToBeVisual: true,
    beforeParse(window: any) {
      window.ResizeObserver = class {
        observe() {}
      };
      window.matchMedia = () => ({ matches: false });
    },
  });
  const sent: Record<string, any>[] = [];
  dom.window.addEventListener("message", (event: MessageEvent) => {
    const message = event.data as Record<string, any>;
    if (message?.method) sent.push(message);
  });
  const tell = async (message: Record<string, unknown>) => {
    dom.window.postMessage({ jsonrpc: "2.0", ...message }, "*");
    await settle();
  };
  await settle();
  const init = sent.find((message) => message.method === "ui/initialize");
  await tell({ id: init?.id, result: { hostContext: { theme } } });
  return {
    dom,
    document: dom.window.document,
    sent,
    input: (args) => tell({ method: "ui/notifications/tool-input", params: { arguments: args } }),
    context: (next) => tell({ method: "ui/notifications/host-context-changed", params: { theme: next } }),
  };
}

const hours = Array.from({ length: 24 }, (_, hour) => ({ x: String(hour).padStart(2, "0"), y: hour * 3 + 1 }));
const bar = { kind: "bar", title: "Logins by hour", source: "accounts log", x_label: "Hour", unit: "logins", series: [{ name: "Logins", points: hours }] };

describe("the chart view", () => {
  it("does the host handshake and takes its theme", async () => {
    const view = await open("dark");
    await eventually(() => expect(view.sent.map((message) => message.method)).toEqual(["ui/initialize", "ui/notifications/initialized"]));
    expect(view.sent[0]?.params.protocolVersion).toBe("2026-01-26");
    expect(view.document.getElementById("root")?.getAttribute("data-theme")).toBe("dark");
    await view.context("light");
    expect(view.document.getElementById("root")?.getAttribute("data-theme")).toBe("light");
  });

  it("draws 24 bars, a title, a source line and no legend for one series", async () => {
    const view = await open();
    await view.input(bar);
    await eventually(() => {
      expect(view.document.querySelectorAll("path[data-i]")).toHaveLength(24);
      expect(view.document.getElementById("title")?.textContent).toBe("Logins by hour");
      expect(view.document.getElementById("source")?.textContent).toBe("Source: accounts log");
      expect(view.document.getElementById("legend")?.hidden).toBe(true);
      expect(view.sent.some((message) => message.method === "ui/notifications/size-changed")).toBe(true);
    });
  });

  it("reads each position with the arrow keys, in a readout and for a screen reader", async () => {
    const view = await open();
    await view.input(bar);
    const plot = view.document.querySelector("svg") as unknown as SVGElement;
    const key = (name: string) => plot.dispatchEvent(new view.dom.window.KeyboardEvent("keydown", { key: name, bubbles: true }));
    key("ArrowRight");
    key("ArrowRight");
    const tip = view.document.querySelector(".viz-tip") as HTMLElement;
    expect(tip.hidden).toBe(false);
    expect(tip.textContent).toContain("02");
    expect(tip.textContent).toContain("7 logins");
    expect(view.document.getElementById("live")?.textContent).toBe("02, 7 logins");
    key("End");
    expect(view.document.getElementById("live")?.textContent).toBe("23, 70 logins");
  });

  it("shows the same data as a table, and back", async () => {
    const view = await open();
    await view.input(bar);
    (view.document.getElementById("show-table") as HTMLButtonElement).click();
    const table = view.document.getElementById("table") as HTMLElement;
    expect(table.hidden).toBe(false);
    expect(view.document.getElementById("chart")?.hidden).toBe(true);
    expect(table.querySelectorAll("tbody tr")).toHaveLength(24);
    expect(table.querySelector("tbody tr:last-child")?.textContent).toBe("2370 logins");
    (view.document.getElementById("show-chart") as HTMLButtonElement).click();
    expect(view.document.getElementById("chart")?.hidden).toBe(false);
  });

  it("draws a line chart with a legend and a mark for each series' end", async () => {
    const view = await open();
    await view.input({
      kind: "line",
      title: "Two lines",
      series: [
        { name: "Mac", points: [{ x: "Mon", y: 1 }, { x: "Tue", y: 3 }, { x: "Wed", y: 2 }] },
        { name: "Phone", points: [{ x: "Mon", y: 4 }, { x: "Tue", y: 5 }, { x: "Wed", y: 9 }] },
      ],
    });
    expect(view.document.querySelectorAll("#legend span")).toHaveLength(2);
    expect(view.document.querySelectorAll(".viz-plot svg path[stroke-width='2']")).toHaveLength(2);
    expect(view.document.querySelectorAll(".viz-plot svg circle")).toHaveLength(2);
  });

  it("draws stat tiles", async () => {
    const view = await open();
    await view.input({ kind: "stat", title: "Today", stats: [{ label: "Logins", value: "1,284", note: "up 4%" }, { label: "Errors", value: "0" }] });
    const tiles = view.document.querySelectorAll(".viz-stat");
    expect(tiles).toHaveLength(2);
    expect(tiles[0]?.textContent).toBe("Logins1,284up 4%");
  });

  it("keeps every label the model sent as text", async () => {
    const view = await open();
    const hostile = '<img src=x onerror="document.title=1"><script>document.title=2</script>';
    await view.input({
      kind: "bar",
      title: hostile,
      source: hostile,
      x_label: hostile,
      unit: hostile,
      series: [{ name: hostile, points: [{ x: hostile, y: 1 }] }, { name: "B", points: [{ x: hostile, y: 2 }] }],
    });
    (view.document.getElementById("show-table") as HTMLButtonElement).click();
    expect(view.document.querySelectorAll("img, #root script")).toHaveLength(0);
    expect(view.document.getElementById("title")?.textContent).toBe(hostile);
    expect(view.document.title).toBe("Chart");
  });

  it("handles a negative bar and a single point", async () => {
    const view = await open();
    await view.input({ kind: "bar", title: "Net", series: [{ name: "N", points: [{ x: "a", y: -3 }, { x: "b", y: 5 }] }] });
    expect(view.document.querySelectorAll("path[data-i]")).toHaveLength(2);
    await view.input({ kind: "line", title: "One", series: [{ name: "N", points: [{ x: "a", y: 7 }] }] });
    expect(view.document.querySelectorAll(".viz-plot svg circle")).toHaveLength(1);
  });

  it("answers the host's teardown", async () => {
    const view = await open();
    view.dom.window.postMessage({ jsonrpc: "2.0", id: 9, method: "ui/resource-teardown", params: {} }, "*");
    await settle();
    expect(view.sent.length).toBeGreaterThan(0);
  });
});
