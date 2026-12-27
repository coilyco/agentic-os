// FitAddon divides the box by a cell read back off the screen, which moves with the row
// count, so a second measure on a boundary lost a row (COI-4127, sizing.md).
import { FitAddon } from "@xterm/addon-fit";
import type { Terminal } from "@xterm/xterm";

// FitAddon's own reserve for a scroll bar.
const SCROLLBAR_PX = 14;

/** Whole cells in `px` of room, for a cell `device` device pixels long. */
export const cellsIn = (px: number, device: number, dpr: number, least: number): number => Math.max(least, Math.floor((px * dpr) / device + 1e-6));

type Rendered = { _core?: { _renderService?: { dimensions?: { device?: { cell?: { width: number; height: number } } } } } };

/** FitAddon, dividing by the device cell, which no row or column count moves. */
export class SteadyFit extends FitAddon {
  private shown: Terminal | undefined;

  override activate(terminal: Terminal): void {
    this.shown = terminal;
    super.activate(terminal);
  }

  override proposeDimensions(): { rows: number; cols: number } | undefined {
    const proposed = super.proposeDimensions();
    const terminal = this.shown;
    const element = terminal?.element;
    const cell = (terminal as unknown as Rendered | undefined)?._core?._renderService?.dimensions?.device?.cell;
    if (!proposed || !terminal || !element?.parentElement || !cell || !(cell.width > 0 && cell.height > 0)) return proposed;
    const box = getComputedStyle(element.parentElement);
    const own = getComputedStyle(element);
    const px = (value: string) => parseInt(value, 10) || 0;
    const bar = terminal.options.scrollback === 0 ? 0 : terminal.options.overviewRuler?.width || SCROLLBAR_PX;
    return {
      cols: cellsIn(px(box.width) - px(own.paddingLeft) - px(own.paddingRight) - bar, cell.width, devicePixelRatio, 2),
      rows: cellsIn(px(box.height) - px(own.paddingTop) - px(own.paddingBottom), cell.height, devicePixelRatio, 1),
    };
  }
}
