import { expect, it, vi } from "vitest";
import { PULL_PX, pullToReload, type Pull } from "./pull-reload";

function rig(scrollTop = 0, enabled = true) {
  const node = document.createElement("div");
  Object.defineProperty(node, "scrollTop", { value: scrollTop });
  const reload = vi.fn();
  const said: Pull[] = [];
  pullToReload(node, { enabled, reload, onPull: (state) => said.push(state) });
  const touch = (type: string, y?: number) => node.dispatchEvent(Object.assign(new Event(type), { touches: y === undefined ? [] : [{ clientY: y }] }));
  const drag = (far: number, ending = "touchend") => (touch("touchstart", 100), touch("touchmove", 100 + far), touch(ending));
  return { drag, reload, said };
}

it("reloads only when let go past the mark", () => {
  const { drag, reload, said } = rig();
  drag(PULL_PX - 1);
  expect(reload).not.toHaveBeenCalled();
  drag(PULL_PX);
  expect(reload).toHaveBeenCalledOnce();
  expect(said).toEqual(["pull", "", "release", ""]);
});

it.each([
  ["scrolled down", 40, true, "touchend"],
  ["earlier messages still to load", 0, false, "touchend"],
  ["a cancelled touch", 0, true, "touchcancel"],
])("never reloads with %s", (_why, top, enabled, ending) => {
  const { drag, reload } = rig(top, enabled);
  drag(PULL_PX * 2, ending);
  expect(reload).not.toHaveBeenCalled();
});
