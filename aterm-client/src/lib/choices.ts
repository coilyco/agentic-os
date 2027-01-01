// Reads a harness's own select menu off the screen so the client can offer
// native buttons for it. Shape and safeguards: the choices reference.
import type { Ask } from "./protocol";
import type { PermissionView } from "./permission";

export interface ChoiceOption {
  label: string;
  description: string;
  /** Claude Code's typed row ("Type something") takes a typed answer instead. */
  freeText: boolean;
  /** A multi-select's checkbox state. Undefined on a row that has no checkbox. */
  checked?: boolean;
  /** The number the harness printed before the label. Typing it addresses the row. */
  number?: number;
  /** The text of the preview box beside the list, on the option it shows (COI-4044). */
  preview?: string;
  /** An ask's own preview. The card shows it on a press, with no harness to redraw. */
  held?: string;
  recommended?: boolean;
}

export interface Choice {
  header: string;
  question: string;
  options: ChoiceOption[];
  cursor: number;
  cancellable: boolean;
  /** Several options may be picked, then submitted together. */
  multi: boolean;
  /** Options scrolled off the top of a screen too short for the dialog. Unreadable. */
  hidden?: number;
  /** The screen asks nothing and waits on Enter, so the card is one Continue button. */
  waiting?: boolean;
  /** The dialog takes a note on `n`, which a question with previews offers. */
  notes?: boolean;
  /** "2 of 4", on a seat's multi-question ask. */
  step?: string;
  /** A permission prompt laid out for reading (COI-6482), set by the pane. */
  permission?: PermissionView;
}

const CURSOR = "❯";
// Claude Code 2.1.341 prints these in lowercase.
const FOOTER = /\b(Enter|Esc) to\b/i;
const RULE = /^[\s│|]*[─━╭╰┌└]{3,}/;
const CHIP = /^[☐☒✔✓■□]\s+/;
// A multi-question dialog opens with a tab bar that does not say which tab is current.
const TAB_BAR = /^←\s+[☐☒✔✓■□]\s/;
// Claude Code 2.1.341 titles the dialog: "Ask · Header", or "Ask", the tabs and Submit.
const ASK_TITLE = /^Ask\s+·\s+/;
const ASK_TABS = /^Ask\s{2,}.*\sSubmit$/;
// 2.1.341 draws this bar beside a question that wraps.
const QUOTE_BAR = /^│\s?/;
const SCROLL_MARK = /^[↑↓]\s/;
// A row read as a plain option answers nothing and brings the card back.
const FREE_TEXT = /^type something( else)?\.?$/i;
const CHECKBOX = /^\[([ ✔✓xX])\]\s+/;
// Next and Submit are rows of their own, with no number, at the label column.
const ACTION_ROW = /^(next|submit)$/i;
const QUESTION_LINES = 8;
// A phone wraps a screen that waits on Enter over many rows. See the choices reference.
const CONTINUE_LINES = 24;
const NUMBERED = /^\s*\d+\.\s/;

function strip(line: string): string {
  return line.replace(/^[\s│|]*?(?=\S)/, (lead) => lead.replace(/[│|]/g, " "));
}

// A screen with nothing to pick, only Enter. See the choices reference.
const CONTINUE_ROW = /^(?:login successful\.\s+)?press enter to continue(?:…|\.{3})?$/i;
// The logo and its dotted rule are not part of what the screen says.
const LOGO_ROW = /[█▓░▄]|^\.{5,}/;

/** A screen that waits on Enter alone, as a card of one row. Only the last row counts. */
function detectContinue(lines: readonly string[]): Choice | null {
  const last = lines.findLastIndex((line) => line.trim() !== "");
  if (last === -1 || !CONTINUE_ROW.test(lines[last]!.trim())) return null;
  const rows: string[] = [];
  for (let row = last - 1; row >= 0 && rows.length < CONTINUE_LINES; row--) {
    const line = lines[row]!;
    if (RULE.test(line) || LOGO_ROW.test(line)) break;
    rows.unshift(line.trim());
  }
  // A row joins the one before unless it opens an item, since a narrow terminal wraps.
  const text = [...rows, /^login successful/i.test(lines[last]!.trim()) ? "Login successful." : ""].reduce((joined, line) => {
    if (line === "") return joined.endsWith("\n") ? joined : `${joined}\n`;
    const opens = /^\d+\.\s/.test(line) || joined === "" || joined.endsWith("\n") || joined.endsWith(":");
    return `${joined}${opens ? (joined === "" || joined.endsWith("\n") ? "" : "\n") : " "}${line}`;
  }, "");
  return { header: "", question: text.trim(), options: [{ label: "Continue", description: "", freeText: false }], cursor: 0, cancellable: false, multi: false, waiting: true };
}

// A question with previews draws a box beside its options, on their rows.
const BOX_TOP = /┌─+┐\s*$/;
const NOTES = /\bn to add notes\b/i;

interface PreviewPane {
  /** The screen with the box and the notes line taken out, so the list reads as usual. */
  lines: string[];
  /** For each of those rows, its row on the screen. */
  origin: number[];
  /** The screen row of the option the box shows, or -1. */
  shown: number;
  text: string;
  notes: boolean;
}

// The last box opening on an option's row, closed by a └ at its column below.
function previewPane(lines: readonly string[]): PreviewPane | null {
  const top = lines.findLastIndex((line) => {
    const at = line.search(BOX_TOP);
    return at > 0 && line.slice(0, at).trim() !== "";
  });
  if (top === -1) return null;
  const column = lines[top]!.search(BOX_TOP);
  const bottom = lines.findIndex((line, at) => at > top && line[column] === "└");
  if (bottom === -1) return null;
  const inside = lines.slice(top + 1, bottom).map((line) => line.slice(column + 1).replace(/│\s*$/, "").replace(/^ /, "").trimEnd());
  let after = bottom + 1;
  // Under the box: blanks and the notes line, at the box's column.
  while (after < lines.length && (lines[after]!.trim() === "" || lines[after]!.search(/\S/) >= column)) after++;
  const kept: string[] = [];
  const origin: number[] = [];
  lines.forEach((line, at) => {
    const left = at >= top && at < after ? line.slice(0, column).trimEnd() : line;
    if (at >= top && at < after && left.trim() === "") return;
    kept.push(left);
    origin.push(at);
  });
  const shown = lines.findIndex((line, at) => at >= top && at < bottom && line.trimStart().startsWith(CURSOR));
  // A narrow terminal wraps the notes line and the footer, so they are read joined.
  const notes = NOTES.test(lines.slice(bottom).join(" ").replace(/\s+/g, " "));
  return { lines: kept, origin, shown, text: inside.join("\n").replace(/\n+$/, ""), notes };
}

/** The last select menu on screen, or null when none is showing. */
export function detectChoice(screen: readonly string[]): Choice | null {
  const stripped = screen.map(strip);
  const waiting = detectContinue(stripped);
  if (waiting) return waiting;
  const pane = previewPane(stripped);
  const lines = pane ? pane.lines : stripped;
  let cursorRow = lines.findLastIndex((line) => line.trimStart().startsWith(CURSOR));
  let column = cursorRow === -1 ? -1 : lines[cursorRow]!.indexOf(CURSOR);
  // A dialog taller than the screen loses its top, highlight included.
  const lost = cursorRow === -1;
  if (lost) {
    const found = optionsWithoutCursor(lines);
    if (!found) return null;
    ({ row: cursorRow, column } = found);
  }
  const optionAt = (line: string): string | null => {
    const lead = line.slice(0, column + 2);
    const rest = line.slice(column + 2);
    if (lead.trim() !== "" && lead.trim() !== CURSOR) return null;
    if (rest.trim() && !rest.startsWith(" ")) return rest.trim();
    return ACTION_ROW.test(rest.trim()) ? rest.trim() : null;
  };
  let top = cursorRow;
  // The rule above "Chat about this" sits between two options.
  const rowAbove = (at: number): number => (RULE.test(lines[at - 1] ?? "") && optionAt(lines[at - 2] ?? "") !== null ? at - 1 : at);
  for (let above = rowAbove(top); above > 0 && (optionAt(lines[above - 1]!) !== null || isDescription(lines[above - 1]!, column)); above = rowAbove(top)) top = above - 1;
  while (top < cursorRow && optionAt(lines[top]!) === null) top++;
  const options: ChoiceOption[] = [];
  let cursor = -1;
  let row = top;
  for (; row < lines.length; row++) {
    const line = lines[row]!;
    const label = optionAt(line);
    if (label !== null) {
      if (line.trimStart().startsWith(CURSOR)) cursor = options.length;
      const numbered = label.replace(/^\d+\.\s+/, "");
      const box = CHECKBOX.exec(numbered);
      const text = box ? numbered.slice(box[0].length) : numbered;
      const printed = /^(\d+)\./.exec(label);
      const preview = pane && pane.origin[row] === pane.shown ? { preview: pane.text } : {};
      options.push({ label: text, description: "", freeText: FREE_TEXT.test(text), ...(box ? { checked: box[1] !== " " } : {}), ...(printed ? { number: Number(printed[1]) } : {}), ...preview });
    } else if (RULE.test(line) && optionAt(lines[row + 1] ?? "") !== null) {
      continue;
    } else if (options.length && isDescription(line, column)) {
      const last = options[options.length - 1]!;
      // Beside a preview box the list is narrow, and a deeper row is the label wrapping.
      if (pane) last.label = `${last.label} ${line.trim()}`;
      else last.description = `${last.description} ${line.trim()}`.trim();
    } else {
      break;
    }
  }
  const footerRows = lines.slice(row, row + 5);
  const footer = footerRows.find((line) => FOOTER.test(line));
  // A narrow terminal wraps the footer onto later rows.
  const footerText = footer === undefined ? "" : footerRows.slice(footerRows.indexOf(footer)).join(" ");
  // The review screen draws no footer, only its Submit answers row.
  const reviewing = options.some((option) => /^submit answers$/i.test(option.label));
  if ((!footer && !reviewing) || options.length < 2 || (cursor === -1 && !lost)) return null;
  // The first option on screen is not the first option when its number is not 1.
  const firstNumber = options.find((option) => option.number !== undefined)?.number ?? 1;
  // A harness that windows its own list marks it with an arrow.
  const windowed = lines.slice(Math.max(0, top - 2), top).some((line) => SCROLL_MARK.test(line.trim()));
  const hidden = windowed ? 0 : Math.max(0, firstNumber - 1);
  // Rows above a clipped dialog's first option are the tail of an option nobody can see.
  if (hidden > 0) return { header: "", question: "", options, cursor, cancellable: /Esc to/i.test(footerText), multi: options.some((option) => option.checked !== undefined), hidden };
  const [first, ...rest] = questionAbove(lines, top).split("\n\n");
  const tabbed = first !== undefined && (TAB_BAR.test(first) || ASK_TABS.test(first));
  const titled = [CHIP, ASK_TITLE].find((mark) => first !== undefined && mark.test(first));
  const header = titled ? first!.replace(titled, "") : "";
  const question = (titled || tabbed ? rest : [first ?? "", ...rest]).join("\n\n").trim();
  const multi = options.some((option) => option.checked !== undefined);
  return { header, question, options, cursor, cancellable: /Esc to/i.test(footerText), multi, ...(pane?.notes ? { notes: true } : {}) };
}

// With no highlight row, the last numbered row above the footer anchors the options.
function optionsWithoutCursor(lines: readonly string[]): { row: number; column: number } | null {
  const footer = lines.findLastIndex((line) => /\bEnter to select\b/i.test(line));
  if (footer === -1 || !/to navigate/.test(lines.slice(footer, footer + 4).join(" "))) return null;
  const row = lines.findLastIndex((line, at) => at < footer && NUMBERED.test(line));
  if (row === -1) return null;
  return { row, column: Math.max(0, lines[row]!.length - lines[row]!.trimStart().length - 2) };
}

function isDescription(line: string, column: number): boolean {
  const indent = line.length - line.trimStart().length;
  return line.trim() !== "" && indent > column + 2;
}

// Paragraphs between the nearest rule and the options, blank lines kept as breaks.
function questionAbove(lines: readonly string[], top: number): string {
  const found: string[] = [];
  let taken = 0;
  for (let row = top - 1; row >= 0 && taken < QUESTION_LINES; row--) {
    if (RULE.test(lines[row]!)) break;
    const drawn = lines[row]!.trim();
    const line = drawn.replace(QUOTE_BAR, "");
    if (SCROLL_MARK.test(line)) continue;
    if (line === "") {
      if (found.length && found[0] !== "") found.unshift("");
      continue;
    }
    found.unshift(line);
    // A barred row is the question for certain, however many a phone wraps it into.
    if (line === drawn) taken++;
  }
  while (found[0] === "") found.shift();
  // The review screen lists a row each: "● question", "→ answer" or "Header:  answer".
  const hard = (line: string): boolean => /^[●→]\s|^[^:]{1,30}:\s{2}/.test(line);
  return found
    .reduce((text, line) => (line === "" ? `${text}\n` : text.endsWith("\n") || !text ? `${text}${line}` : `${text}${hard(line) ? "\0" : " "}${line}`), "")
    .replace(/\n/g, "\n\n")
    .replace(/\0/g, "\n")
    .trim();
}

// A counter in the dialog's text, such as an away-timer, must not remake the card.
const counted = (text: string): string => text.replace(/\d+/g, "#");

/** What makes two readings of the screen one card. The cursor and counters do not. */
export function choiceKey(choice: Choice): string {
  const rows = choice.options.map((option) => [counted(option.label), counted(option.description), option.freeText, option.checked ?? null]);
  return JSON.stringify([choice.header, counted(choice.question), rows]);
}

const rowsOf = (choice: Choice): string => JSON.stringify(choice.options.map((option) => [counted(option.label), counted(option.description), option.freeText, option.checked ?? null]));

// `part` is `whole` with its start cut off by the screen's top edge.
const clippedOf = (whole: string, part: string): boolean => part.length < whole.length && counted(whole).endsWith(counted(part));

// One card though `choiceKey` differs: a tall dialog's top rows come and go.
export function sameCard(shown: Choice, found: Choice): boolean {
  if (rowsOf(shown) !== rowsOf(found) || shown.hidden || found.hidden) return false;
  if (shown.header === found.header) return counted(shown.question) === counted(found.question);
  // Only a header that came or went means a clipped top. Two headers are two questions.
  if (shown.header !== "" && found.header !== "") return false;
  return counted(shown.question) === counted(found.question) || clippedOf(shown.question, found.question) || clippedOf(found.question, shown.question);
}

// The answered menu as its own keys redraw it: typed row filled, boxes ticked.
export function stillAnswering(pressed: Choice, found: Choice): boolean {
  if (counted(pressed.question) !== counted(found.question) || pressed.options.length !== found.options.length) return false;
  return pressed.options.every((option, at) => option.freeText || (counted(option.label) === counted(found.options[at]!.label) && counted(option.description) === counted(found.options[at]!.description)));
}

/** Take a new reading of the same card in place, keeping the text the screen lost. */
export function followReading(shown: Choice, found: Choice): void {
  if (shown.cursor !== found.cursor) shown.cursor = found.cursor;
  // The box follows the highlight and the key leaves it out.
  found.options.forEach((option, at) => {
    if (shown.options[at] && shown.options[at]!.preview !== option.preview) shown.options[at]!.preview = option.preview;
  });
  if (found.header !== "" && shown.header !== found.header) shown.header = found.header;
  // The countdown ticks on each redraw.
  if (found.permission) shown.permission = found.permission;
  // A counter in the question ticks in place, without making a new card.
  if (shown.question !== found.question && !clippedOf(shown.question, found.question)) shown.question = found.question;
}

const ADVANCE = /^(next|submit( answers)?|done)$/i;

/** The row that moves a multi-step menu on, or -1. The card pins it. */
export function advanceIndex(choice: Choice): number {
  return choice.multi ? -1 : choice.options.findIndex((option) => !option.freeText && ADVANCE.test(option.label));
}

/** The review screen's own Cancel row when the card's Cancel already does it, or -1. */
export function echoIndex(choice: Choice): number {
  const review = choice.cancellable && choice.options.some((option) => /^submit answers$/i.test(option.label));
  return review ? choice.options.findIndex((option) => /^cancel$/i.test(option.label)) : -1;
}

/** A multi-select's unnumbered Next or Submit row, or -1. */
export function nextRowIndex(choice: Choice): number {
  return choice.multi ? choice.options.findIndex((option) => option.checked === undefined && !option.freeText && ADVANCE.test(option.label)) : -1;
}

const DOWN = "\x1b[B";
const UP = "\x1b[A";

/** Key chunks for a native multi-select. See the choices reference. */
export function keysForPicks(choice: Choice, picks: number[], text = ""): string[] {
  // Nothing here knows where the highlight is, so no arrow count is right.
  if (choice.cursor === -1) return [];
  const chunks: string[] = [];
  let at = choice.cursor;
  const move = (to: number): void => {
    if (to === at) return;
    chunks.push((to > at ? DOWN : UP).repeat(Math.abs(to - at)));
    at = to;
  };
  choice.options.forEach((option, index) => {
    if (option.checked === undefined) return;
    const wanted = picks.includes(index);
    if (option.freeText) {
      if (wanted && text) {
        move(index);
        chunks.push(text);
      } else if (!wanted && option.checked) {
        move(index);
        chunks.push("\r");
      }
    } else if (wanted !== option.checked) {
      move(index);
      chunks.push("\r");
    }
  });
  const next = nextRowIndex(choice);
  if (next !== -1) {
    move(next);
    chunks.push("\r");
  }
  return chunks;
}

// A note goes with a previewed option, never with the "Chat about this" row.
const CHAT_ROW = /^chat about this$/i;

/** The row under the rule that leaves for a chat. It has no preview and no note. */
export const isChatRow = (option: ChoiceOption | undefined): boolean => CHAT_ROW.test(option?.label ?? "");

/** Whether the card may send a note with this option. */
export const takesNote = (choice: Choice, index: number): boolean => choice.notes === true && choice.cursor !== -1 && !choice.options[index]?.freeText && !isChatRow(choice.options[index]);

/** Key chunks to reach `target`, type `text`, and confirm. See the choices reference. */
export function keysFor(choice: Choice, target: number, text = "", note = ""): string[] {
  // 2.1.318 answers a single-select on a typed number wherever the highlight is.
  if (choice.cursor === -1) {
    const printed = choice.options[target]?.number;
    return printed === undefined || choice.options[target]?.freeText ? [] : [String(printed)];
  }
  const steps = target - choice.cursor;
  const arrow = steps > 0 ? DOWN : UP;
  // A highlight that never moved answers "notes only", so nudge it off and back first.
  // Observed on 2.1.334, see the choices reference.
  if (note && takesNote(choice, target)) {
    const touch = steps !== 0 ? arrow.repeat(Math.abs(steps)) : target < choice.options.length - 1 ? DOWN + UP : UP + DOWN;
    return [touch, "n", note, "\r"];
  }
  const chunks = [arrow.repeat(Math.abs(steps)), text, "\r"];
  return chunks.filter((chunk) => chunk !== "");
}

/** Arrows that move the highlight onto `target` and answer nothing. */
export function keysToPreview(choice: Choice, target: number): string[] {
  const steps = target - choice.cursor;
  return choice.cursor === -1 || steps === 0 ? [] : [(steps > 0 ? DOWN : UP).repeat(Math.abs(steps))];
}

export const CANCEL = ["\x1b"];

/** An `ask_choice` from the daemon, in the card's shape. "Other" becomes a typed row. */
export function choiceFromAsk(ask: Ask): Choice {
  const options: ChoiceOption[] = ask.options.map((option) => ({ label: option.label, description: option.description, freeText: false, ...(option.preview ? { held: option.preview } : {}), ...(option.recommended ? { recommended: true } : {}) }));
  if (ask.allowOther) options.push({ label: "Type something.", description: "", freeText: true });
  const step = ask.total && ask.total > 1 ? { step: `${ask.position} of ${ask.total}` } : {};
  return { header: ask.header, question: ask.question, options, cursor: 0, cancellable: true, multi: ask.multi, ...step };
}

/** Card picks as the daemon wants them: its own options, with "Other" as text only. */
export function askAnswer(ask: Ask, picks: number[], text?: string): { picks: number[]; text?: string } {
  const own = picks.filter((pick) => pick < ask.options.length);
  const typed = ask.allowOther && picks.some((pick) => pick >= ask.options.length) ? text?.trim() : undefined;
  return typed ? { picks: own, text: typed } : { picks: own };
}
