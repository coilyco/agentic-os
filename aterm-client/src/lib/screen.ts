/** Where the harness is drawing, whatever the reader has scrolled to. */
export interface RowSource {
  baseY: number;
  getLine(row: number): { translateToString(trimRight: boolean): string } | undefined;
}

/** The live screen's rows. Scrollback rows would close the card. */
export function screenRows(buffer: RowSource, rows: number): string[] {
  return Array.from({ length: rows }, (_, at) => buffer.getLine(buffer.baseY + at)?.translateToString(true) ?? "");
}

/** Nothing drawn on the live screen yet, as before a seat prints its first line. */
export function isBlank(rows: readonly string[]): boolean {
  return rows.every((row) => row.trim() === "");
}

/** A row of the live screen with its cells, for reading what the text does not say. */
export interface CellRow {
  length: number;
  isWrapped: boolean;
  translateToString(trimRight: boolean): string;
  getCell(x: number): { isBgDefault(): boolean; isInverse?(): number } | undefined;
}

export interface CellRowSource {
  baseY: number;
  getLine(row: number): CellRow | undefined;
}

export interface TabBarCells {
  text: string;
  /** Columns with a background or reverse video: how the current tab is marked. */
  highlighted: number[];
}

/** The dialog's tab bar and its highlighted cells, or null when none is showing. */
export function tabBarReading(buffer: CellRowSource, rows: number): TabBarCells | null {
  for (let at = rows - 1; at >= 0; at--) {
    const line = buffer.getLine(buffer.baseY + at);
    if (!line || line.isWrapped) continue;
    const start = line.translateToString(true);
    const ask = /^\s*Ask\s{2,}\S/u.test(start);
    if (!ask && !/^\s*←\s+[☐☒✔✓■□]/u.test(start)) continue;
    // A bar wider than the terminal wraps, so its rows are read as one line.
    let text = "";
    const highlighted: number[] = [];
    let next: CellRow | undefined = line;
    for (let row = at; next; row++, next = buffer.getLine(buffer.baseY + row)) {
      // The "Ask" bar is wrapped by the harness, so its rows run to the blank one.
      if (row > at && !(ask ? next.translateToString(true).trim() : next.isWrapped)) break;
      const offset = text.length;
      const part = next.translateToString(false);
      for (let x = 0; x < part.length; x++) {
        const cell = next.getCell(x);
        if (cell && (!cell.isBgDefault() || cell.isInverse?.())) highlighted.push(offset + x);
      }
      text += part;
    }
    // Prose can open with "Ask", so only a bar that reaches Submit counts.
    if (ask && !/\sSubmit\s*$/u.test(text)) continue;
    return { text: text.trimEnd(), highlighted };
  }
  return null;
}
