import { afterEach, describe, expect, it, vi } from "vitest";
import { moveMs, slideFrom } from "./motion";

const animate = vi.fn(() => ({}) as Animation);
const engine = (reduce: boolean) => {
  vi.stubGlobal("Element", { prototype: { animate } });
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
    vi.stubGlobal("Element", { prototype: {} });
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
