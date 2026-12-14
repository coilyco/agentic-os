// COI-4940: what the Android app is told to draw. Kotlin only lays it out.
import { describe, expect, it, vi } from "vitest";
import { homeTiles, pinToHome, syncHomeWidgets } from "./home-widgets";
import { decodeWidgets } from "./widgets";
import { widgetFrames } from "../testing/widget-frames";

const NOW = new Date(2026, 11, 14, 14, 45).getTime();
const widgets = decodeWidgets(widgetFrames(NOW));

describe("home-screen tiles", () => {
  it("words each tile with the date, since it is read on later days", () => {
    const [pulls, , market, empty] = homeTiles(widgets, NOW);
    expect(pulls).toMatchObject({ id: "wg_pulls", status: "as of Dec 14 14:35", warn: false, link: "https://example.com/pulls" });
    expect(pulls!.blocks[0]).toEqual({ type: "stat", label: "Open", value: "5" });
    expect(market).toMatchObject({ status: "Not allowed to update // as of Dec 14 11:25", warn: true, link: "" });
    expect(empty).toMatchObject({ blocks: [], status: "Waiting for first data" });
  });

  it("sends one host's whole set, and nothing outside the Android app", async () => {
    const invoke = vi.fn(async () => null);
    await syncHomeWidgets("saved:mac", widgets, invoke, NOW);
    expect(invoke).toHaveBeenCalledWith("plugin:homewidgets|sync", { host: "saved:mac", tiles: JSON.stringify(homeTiles(widgets, NOW)) });
    await expect(syncHomeWidgets("saved:mac", widgets, null)).resolves.toBeUndefined();
  });

  it("says when Android would not take a widget", async () => {
    expect(await pinToHome("h", "wg_1", async () => ({ asked: true }))).toBe(true);
    expect(await pinToHome("h", "wg_1", async () => ({ asked: false }))).toBe(false);
    expect(await pinToHome("h", "wg_1", async () => Promise.reject(new Error("no")))).toBe(false);
    expect(await pinToHome("h", "wg_1", null)).toBe(false);
  });
});
