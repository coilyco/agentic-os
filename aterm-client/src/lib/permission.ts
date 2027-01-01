// Reads a permission prompt off the screen: what runs, why it stopped, and the
// harness's own block countdown (COI-6482). The choice card still answers it.

export interface PermissionView {
  /** The dialog's heading, such as "Bash command". */
  title: string;
  /** The script as drawn, line breaks kept, common indent removed. */
  script: string[];
  /** Why the harness stopped, such as "This shell -c script runs rm". */
  reason: string;
  /** The harness's own question, such as "Do you want to proceed?". */
  ask: string;
  /** Seconds left, when the screen prints a countdown. */
  secondsLeft: number | null;
  /** When it was read, so the card counts down between redraws. */
  readAt: number;
}

const SOLID_RULE = /^\s*[─━]{3,}\s*$/;
const FIRST_OPTION = /^\s*(?:❯\s*)?1\.\s/;
// "Claude Code will automatically block this request in 1:13, to avoid ..."
const COUNTDOWN = /block this request in\s+(\d+):(\d{2})/i;
const indentOf = (row: string): number => row.length - row.trimStart().length;

/** The prompt's parts, or null when no numbered question is on screen. */
export function readPermission(rows: readonly string[], now: number = Date.now()): PermissionView | null {
  const first = rows.findLastIndex((row) => FIRST_OPTION.test(row));
  if (first === -1) return null;
  const askAt = rows.findLastIndex((row, at) => at < first && row.trim() !== "");
  const ruleAt = rows.findLastIndex((row, at) => at < askAt && SOLID_RULE.test(row));
  if (askAt === -1) return null;
  const region = rows.slice(ruleAt + 1, askAt).map((row) => row.trimEnd());
  // A short screen scrolls the rule and heading away. The rest still reads.
  const headed = ruleAt !== -1;
  const titleAt = headed ? region.findIndex((row) => row.trim() !== "") : -1;
  if (headed && titleAt === -1) return null;
  const title = headed ? region[titleAt]!.trim() : "";
  const margin = headed ? indentOf(region[titleAt]!) : indentOf(rows[askAt]!);
  const blocks: string[][] = [[]];
  for (const row of region.slice(titleAt + 1)) {
    if (row.trim() === "") {
      if (blocks[blocks.length - 1]!.length) blocks.push([]);
    } else blocks[blocks.length - 1]!.push(row);
  }
  // Indented blocks are what runs. Blocks at the title's margin are the harness.
  const shown = blocks.filter((block) => block.length);
  const drawn = shown.filter((block) => Math.min(...block.map(indentOf)) > margin);
  const spoken = shown.filter((block) => !drawn.includes(block));
  const script = drawn.flat();
  const common = script.length ? Math.min(...script.map(indentOf)) : 0;
  const counting = rows.slice(Math.max(0, ruleAt)).join(" ").replace(/\s+/g, " ");
  const left = COUNTDOWN.exec(counting);
  const reason = spoken
    .map((block) => block.map((row) => row.trim()).join(" "))
    .filter((text) => !COUNTDOWN.test(text) && !/automatically block/i.test(text))
    .join(" ")
    .trim();
  const asked = rows[askAt]!.trim();
  return { title, script: script.map((row) => row.slice(common)), reason, ask: asked, secondsLeft: left ? Number(left[1]) * 60 + Number(left[2]) : null, readAt: now };
}

/** "1:13" for 73 seconds. */
export const clock = (seconds: number): string => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
