// What a terminal tells the daemon about its own box.

export interface Box {
  rows: number;
  cols: number;
}

// An unmeasurable host has no box: xterm's size is the PTY's, not this client's.
export function boxToReport(proposed: Box | undefined, panning: boolean, own: Box): Box | null {
  if (proposed) return proposed;
  return panning ? null : own;
}

/** Under a card a shorter box, such as a phone's keyboard, keeps its rows (COI-4955). */
export function keepsRows(asked: Box, reported: Box | undefined, covered: boolean): boolean {
  return covered && reported !== undefined && asked.cols === reported.cols && asked.rows < reported.rows;
}

// Rows asked beyond the box while a dialog is clipped (COI-3447). See sizing.md.
export const TALL_STEP = 24;
export const TALL_MAX = 96;
export const TALL_RELEASE_MS = 1500;

export interface TallView {
  /** A dialog is on the screen. */
  dialog: boolean;
  /** Options sit above the top row, where nobody can read them. */
  clipped: boolean;
  /** xterm is as tall as the last ask. A raw client elsewhere can cap the rows. */
  honored: boolean;
  /** How long no dialog has been on the screen. */
  idleMs: number;
}

/** Rows beyond the box: grows while a dialog is clipped, drops once it is gone. */
export function nextTall(tall: number, view: TallView): number {
  if (view.clipped && view.honored) return Math.min(TALL_MAX, tall + TALL_STEP);
  if (!view.dialog && view.idleMs >= TALL_RELEASE_MS) return 0;
  return tall;
}

export interface Drawn {
  /** The PTY as xterm paints it, padding included, and one cell. */
  width: number;
  height: number;
  cellWidth: number;
  cellHeight: number;
}

// A fit leaves under a cell over, so two cells is a gap.
const GAP_CELLS = 2;

/** Whether the PTY is smaller than its box, so the leftover shows (COI-4197). */
export function letterboxed(drawn: Drawn, boxWidth: number, boxHeight: number): boolean {
  if (drawn.width <= 0 || drawn.height <= 0) return false;
  return boxWidth - drawn.width > drawn.cellWidth * GAP_CELLS || boxHeight - drawn.height > drawn.cellHeight * GAP_CELLS;
}

// A window coming back fires focus and visibilitychange together.
export const FOCUS_GAP_MS = 600;

/** Whether a look may be said again, or the last say was just now. */
export const focusDue = (now: number, lastAt: number): boolean => now - lastAt >= FOCUS_GAP_MS;
