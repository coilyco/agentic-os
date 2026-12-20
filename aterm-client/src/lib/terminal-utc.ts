// Local times on a seat's raw screen (COI-5514). The screen is a grid of cells, and
// local words are often wider than the UTC they stand for. So they cover it only when
// the cells after it are blank, and otherwise wait behind a hover or a tap.
// Copy and selection read xterm's buffer, which nothing here touches.
import type { Terminal } from "@xterm/xterm";

import { harnessBox } from "./harness";
import { screenRows } from "./screen";
import { splitUtc, utcElement, type UtcOptions } from "./utc-times.js";

export interface TermTime {
  /** The buffer row, its first cell, and how many cells the UTC words take. */
  row: number;
  col: number;
  cells: number;
  /** Cells the local words may cover without hiding anything. */
  room: number;
  /** Where the words start in the row's own text. */
  at: number;
  raw: string;
  local: string;
}

// The parts of xterm's buffer this reads.
interface Line {
  readonly isWrapped: boolean;
  translateToString(trimRight?: boolean): string;
  getCell(x: number): { getChars(): string; getWidth(): number } | undefined;
}
type Buffer = { getLine(row: number): Line | undefined };

// A row broken after a date or a range's dash, which the time under it belongs to.
const CUT = /(?:\d-\d\d|[-\u2013]|\dT)$/;
// Indent and box edges, which may stand before a row's first words or after its last.
const EDGE = /^[\s\u2500-\u257f|]*/;
const TAIL = /[\s\u2500-\u257f|]+$/;

/** Times on rows `first` to `last`, a wrapped row read with the rows it continues. */
export function rowTimes(buffer: Buffer, first: number, last: number, cols: number, anchor: number, options?: UtcOptions): TermTime[] {
  const out: TermTime[] = [];
  let start = first;
  while (start > 0 && buffer.getLine(start)?.isWrapped) start--;
  while (start <= last) {
    let end = start;
    while (buffer.getLine(end + 1)?.isWrapped) end++;
    // This runs on every draw, so a line with no time reads no cells.
    let plain = "";
    for (let row = start; row <= end; row++) plain += buffer.getLine(row)?.translateToString(false) ?? "";
    if (!/\dZ/.test(plain)) {
      start = end + 1;
      continue;
    }
    let text = "";
    // The cell behind each UTF-16 unit: a wide character is one unit on two cells.
    const places: { row: number; col: number }[] = [];
    const rowStart = new Map<number, number>();
    for (let row = start; row <= end; row++) {
      const line = buffer.getLine(row);
      rowStart.set(row, text.length);
      for (let col = 0; col < cols; col++) {
        const cell = line?.getCell(col);
        if (!cell || cell.getWidth() === 0) continue;
        const chars = cell.getChars() || " ";
        for (let unit = 0; unit < chars.length; unit++) places.push({ row, col });
        text += chars;
      }
    }
    let at = 0;
    for (const part of splitUtc(text, anchor, options)) {
      const from = at;
      at += part.raw.length;
      if (!part.local) continue;
      const head = places[from]!;
      const tail = places[at - 1]!;
      if (head.row !== tail.row || head.row < first || head.row > last) continue;
      const lead = text.slice(0, from).replace(EDGE, "");
      const above = buffer.getLine(start - 1)?.translateToString(true).replace(TAIL, "") ?? "";
      if (!lead && !/^\d{2,4}-/.test(part.raw) && CUT.test(above)) continue;
      let next = at;
      while (next < text.length && places[next]!.row === head.row && text[next] === " ") next++;
      const cells = tail.col + 1 - head.col;
      // One blank stays between the local words and whatever comes after.
      const open = next >= text.length || places[next]!.row !== head.row;
      const room = open ? cols - head.col : cells + Math.max(0, next - at - 1);
      out.push({ row: head.row, col: head.col, cells, room, at: from - rowStart.get(head.row)!, raw: part.raw, local: part.local });
    }
    start = end + 1;
  }
  return out;
}

/** Puts local words into a folded row's own text, where any width reflows. */
function convertRow(row: Element, times: readonly TermTime[]): void {
  const walker = document.createTreeWalker(row, NodeFilter.SHOW_TEXT);
  const nodes: Text[] = [];
  for (let node = walker.nextNode(); node; node = walker.nextNode()) nodes.push(node as Text);
  let before = 0;
  for (const node of nodes) {
    const length = node.data.length;
    // Last first, so an earlier offset still holds after a later time is cut out.
    for (const time of times.filter((each) => each.at >= before && each.at < before + length).reverse()) {
      const from = time.at - before;
      if (node.parentElement?.closest(".utc") || node.data.slice(from, from + time.raw.length) !== time.raw) continue;
      node.splitText(from + time.raw.length);
      node.splitText(from).replaceWith(utcElement(document, time));
    }
    before += length;
  }
}

/** Keeps the screen's times local. Call `paint` after each draw. */
export function terminalUtc(terminal: Terminal, host: HTMLElement): { paint(wrapping: boolean): void } {
  const layer = document.createElement("div");
  layer.className = "term-utc";
  // What a person tapped, by buffer line, so a redraw keeps it.
  const tapped = new Set<string>();
  let drawn = "";

  const clear = () => {
    drawn = "";
    layer.replaceChildren();
  };

  function paint(wrapping: boolean): void {
    const screen = host.querySelector<HTMLElement>(".xterm-screen");
    if (!screen) return;
    const buffer = terminal.buffer.active;
    const top = buffer.viewportY;
    let found = rowTimes(buffer, top, top + terminal.rows - 1, terminal.cols, Date.now());
    // The harness's input box holds what a person is typing, which stays as typed.
    if (found.length && top === buffer.baseY) {
      const box = harnessBox(screenRows(buffer, terminal.rows));
      if (box) found = found.filter((time) => time.row < top + box.top);
    }
    if (wrapping) {
      // Folded rows reflow, so no cell is where the grid says.
      clear();
      if (!found.length) return;
      host.querySelectorAll(".xterm-rows > div").forEach((row, index) => convertRow(row, found.filter((time) => time.row === top + index)));
      return;
    }
    if (!found.length) return clear();
    const width = screen.clientWidth / Math.max(terminal.cols, 1);
    const height = screen.clientHeight / Math.max(terminal.rows, 1);
    const { background = "", foreground = "" } = terminal.options.theme ?? {};
    const next = JSON.stringify([found, top, [...tapped], width, height, background, terminal.options.fontSize]);
    if (layer.parentElement !== screen) screen.append(layer);
    else if (next === drawn) return;
    drawn = next;
    layer.style.font = `${terminal.options.fontSize}px/${height}px ${terminal.options.fontFamily}`;
    layer.replaceChildren(
      ...found.map((time) => {
        const key = `${time.row}:${time.col}:${time.raw}`;
        const fits = time.local.length <= time.room;
        const open = tapped.has(key);
        const mark = document.createElement("span");
        mark.className = "term-time";
        mark.dataset.fits = String(fits);
        if (open) mark.dataset.open = "";
        mark.title = fits && !open ? time.raw : time.local;
        mark.style.left = `${time.col * width}px`;
        mark.style.top = `${(time.row - top) * height}px`;
        mark.style.height = `${height}px`;
        mark.style.width = `${(fits && !open ? Math.max(time.local.length, time.cells) : time.cells) * width}px`;
        if (fits && !open) {
          const said = document.createElement("span");
          said.textContent = time.local;
          mark.append(said);
          mark.style.background = background;
          mark.style.color = foreground;
        } else if (open && !fits) {
          const said = document.createElement("span");
          said.className = "term-time-said";
          // The first row has nothing above it to draw over.
          if (time.row === top) said.dataset.below = "";
          said.textContent = time.local;
          mark.append(said);
        }
        mark.addEventListener("click", () => {
          if (!tapped.delete(key)) tapped.add(key);
          paint(false);
        });
        return mark;
      }),
    );
  }

  return { paint };
}
