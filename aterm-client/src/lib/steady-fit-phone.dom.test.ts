import type { Terminal } from "@xterm/xterm";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SteadyFit } from "./steady-fit";

// A phone-height box, a Pixel 7 at 2.625 device pixels per CSS pixel, with the vertical
// padding on xterm's own element where FitAddon subtracts it (COI-4092).
describe("SteadyFit on a phone-height box", () => {
  afterEach(() => vi.unstubAllGlobals());

  const DPR = 2.625;
  const DEVICE_CELL = { width: 24, height: 48 };
  const css = { width: DEVICE_CELL.width / DPR, height: DEVICE_CELL.height / DPR };

  function ask(hostPx: number, pad: { top: number; bottom: number }, on: "xterm" | "host" = "xterm") {
    vi.stubGlobal("devicePixelRatio", DPR);
    const host = document.createElement("div");
    host.style.height = `${hostPx}px`;
    host.style.width = "390px";
    const element = document.createElement("div");
    element.className = "xterm";
    const holder = on === "xterm" ? element : host;
    holder.style.paddingTop = `${pad.top}px`;
    holder.style.paddingBottom = `${pad.bottom}px`;
    host.append(element);
    document.body.append(host);
    const terminal = {
      element,
      options: { scrollback: 1000 },
      _core: { _renderService: { dimensions: { css: { cell: css }, device: { cell: DEVICE_CELL } } } },
    } as unknown as Terminal;
    const fit = new SteadyFit();
    fit.activate(terminal);
    const rows = fit.proposeDimensions()!.rows;
    host.remove();
    return rows;
  }

  // What the screen draws for `rows`: their cells and the padding round them.
  const drawn = (rows: number, pad: { top: number; bottom: number }) => rows * css.height + pad.top + pad.bottom;

  it.each([
    { host: 719, pad: { top: 6, bottom: 6 } },
    { host: 640, pad: { top: 6, bottom: 6 } },
    { host: 487, pad: { top: 6, bottom: 10 } },
    { host: 400, pad: { top: 0, bottom: 0 } },
  ])("asks for the rows that fit in a $host px box, and no more", ({ host, pad }) => {
    const rows = ask(host, pad);
    expect(drawn(rows, pad), "the rows asked for are all shown").toBeLessThanOrEqual(host + 1e-6);
    expect(drawn(rows + 1, pad), "one more row would be cropped").toBeGreaterThan(host);
  });

  it("does not count the padding into the room, so the first row stays under the header", () => {
    const padded = ask(719, { top: 6, bottom: 6 });
    const bare = ask(719, { top: 0, bottom: 0 });
    expect(bare - padded, "12 px of padding costs a row at this cell, not none and not two").toBe(1);
  });

  // COI-4092's shape: a border-box host holds the padding in its computed height, and
  // FitAddon subtracts only xterm's own. So the padding stays on `.xterm`.
  it("would ask for rows it cannot show if the padding sat on the host", () => {
    const pad = { top: 12, bottom: 12 };
    const rows = ask(719, pad, "host");
    expect(drawn(rows, pad), "rows asked for exceed the room").toBeGreaterThan(719);
  });
});
