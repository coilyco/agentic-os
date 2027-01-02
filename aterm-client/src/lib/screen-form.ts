// A harness form no card reader knows, such as an MCP server asking for input. Its text
// goes on a card with the keys its footer documents, so a phone can answer (COI-6368).
import { menuFooterShowing } from "./menu-footer";
import type { TuiState } from "./protocol";

export interface ScreenForm {
  title: string;
  /** The form's rows under its title, dedented, no blank ones, the cursor row marked. */
  rows: string[];
  /** Whether the cursor row is a row of buttons, which move sideways. */
  sideways: boolean;
  tab: boolean;
}

export const FORM_KEYS = { up: "\x1b[A", down: "\x1b[B", right: "\x1b[C", left: "\x1b[D", enter: "\r", esc: "\x1b", tab: "\t" } as const;

const RULE = /^[\s│|]*[─━]{8,}\s*$/;
const FOOTER_ROW = /\b(?:enter|esc|tab)\b.*\bto\b|↑\/↓ to|←\/→ to/i;
// A row of buttons: the cursor glyph, then two or more words set apart by a gap.
const BUTTON_ROW = /^\s*❯\s+\S+(?:\s{2,}\S+)+\s*$/;
const MAX_ROWS = 40;

/** The form on screen, or null with no footer showing or the seat not held. */
export function readScreenForm(tui: TuiState | undefined, rows: readonly string[]): ScreenForm | null {
  if (tui === "idle" || tui === "busy" || !menuFooterShowing(rows)) return null;
  const used = rows.map((row) => row.replace(/\s+$/, ""));
  while (used.length && used[used.length - 1] === "") used.pop();
  const tail = used.length - 4;
  const hit = used.slice(-4).findIndex((row) => FOOTER_ROW.test(row));
  const footerAt = hit === -1 ? used.length - 1 : Math.max(tail, 0) + hit;
  const rule = used.findLastIndex((row, index) => index < footerAt && RULE.test(row));
  const body = used.slice(rule === -1 ? Math.max(0, footerAt - MAX_ROWS) : rule + 1, footerAt);
  while (body.length && body[0]!.trim() === "") body.shift();
  while (body.length && body[body.length - 1]!.trim() === "") body.pop();
  const first = body.shift();
  if (first === undefined) return null;
  const indent = Math.min(...body.filter((row) => row.trim() !== "").map((row) => row.length - row.trimStart().length), Infinity);
  // Blank rows only space the harness's paragraphs, and a phone card has few to spare.
  const shown = body.filter((row) => row.trim() !== "").map((row) => (Number.isFinite(indent) ? row.slice(Math.min(indent, row.length - row.trimStart().length)) : row));
  const footer = used.slice(footerAt).join(" ");
  return { title: first.trim(), rows: shown.slice(0, MAX_ROWS), sideways: body.some((row) => BUTTON_ROW.test(row)), tab: /\btab\b/i.test(footer) };
}
