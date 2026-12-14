import { afterEach, describe, expect, it, vi } from "vitest";
import { fadeInView, moveMs, slideFrom } from "./motion";

const animate = vi.fn(() => ({}) as Animation);
// A function, since a failing assertion asks `instanceof Element` while printing itself.
const elements = (prototype: object) => vi.stubGlobal("Element", Object.assign(function () {}, { prototype }));
const engine = (reduce: boolean) => {
  elements({ animate });
  vi.stubGlobal("matchMedia", () => ({ matches: reduce }));
};
const element = (left: number) => ({ dataset: {}, animate, getBoundingClientRect: () => ({ left }) }) as unknown as HTMLElement;

afterEach(() => {
  vi.unstubAllGlobals();
  animate.mockClear();
});

describe("moveMs", () => {
  it("is 0 under reduced motion, and the length asked otherwise", () => {
    engine(true);
    expect(moveMs(180)).toBe(0);
    engine(false);
    expect(moveMs(180)).toBe(180);
  });

  it("is 0 where the engine cannot animate", () => {
    elements({});
    expect(moveMs(180)).toBe(0);
  });
});

describe("slideFrom", () => {
  const settled = { translate: "0px 0", clipPath: "inset(0 0px 0 0)" };

  it("starts where the element was, clipped to its final right edge", () => {
    engine(false);
    slideFrom(element(68), 280);
    const start = { translate: "212px 0", clipPath: "inset(0 212px 0 0)" };
    expect(animate).toHaveBeenCalledWith([start, settled], expect.objectContaining({ duration: 220 }));
  });

  it("reaches past its own box to that edge when the start falls short of it", () => {
    engine(false);
    slideFrom(element(280), 68);
    const start = { translate: "-212px 0", clipPath: "inset(0 -212px 0 0)" };
    expect(animate).toHaveBeenCalledWith([start, settled], expect.anything());
  });

  it("does nothing under reduced motion, or when the edge did not move", () => {
    engine(true);
    slideFrom(element(68), 280);
    engine(false);
    slideFrom(element(68), 68);
    expect(animate).not.toHaveBeenCalled();
  });
});

describe("fadeInView", () => {
  it.each([
    ["focus", ".transcript-slot .transcript"],
    ["default", ".transcript-slot .transcript"],
    ["verbose", ".transcript-slot .transcript"],
    ["raw-wrapped", ".rawscreen"],
    ["raw-unwrapped", ".rawscreen"],
  ])("fades what %s puts on screen", async (choice, shown) => {
    engine(false);
    const querySelector = vi.fn(() => ({ animate }));
    vi.stubGlobal("document", { querySelector });
    fadeInView(choice);
    await vi.waitFor(() => expect(animate).toHaveBeenCalled());
    expect(querySelector).toHaveBeenCalledWith(shown);
  });
});
