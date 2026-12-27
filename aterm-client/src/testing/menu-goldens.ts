// What choices.ts reads and types for every recorded claude screen, as the daemon's Go
// port must (COI-5892). The script writes it and a test pins it.
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { advanceIndex, detectChoice, echoIndex, isChatRow, keysFor, keysForPicks, keysToPreview, nextRowIndex, takesNote } from "../lib/choices.ts";

export const GOLDEN_FILE = "aterm/testdata/menu-goldens.json";
const SOURCES = ["aterm-client/src/testing/fixtures/captures", "aterm/testdata/claude-screens"];
const TYPED = "typed words";
const NOTE = "a note";

/** Goldens for every recorded screen under `root`, a repo root, by relative path. */
export function buildGoldens(root: string): unknown {
  const screens: Record<string, unknown> = {};
  for (const dir of SOURCES) {
    for (const name of readdirSync(join(root, dir)).filter((file) => file.endsWith(".txt")).sort()) {
      const path = `${dir}/${name}`;
      const choice = detectChoice(readFileSync(join(root, path), "utf8").replace(/\n+$/, "").split("\n"));
      if (!choice) {
        screens[path] = { choice: null };
        continue;
      }
      const all = choice.options.map((_, at) => at);
      screens[path] = {
        choice,
        each: choice.options.map((option, at) => ({
          single: keysFor(choice, at),
          ...(option.freeText ? { typed: keysFor(choice, at, TYPED) } : {}),
          ...(takesNote(choice, at) ? { noted: keysFor(choice, at, "", NOTE) } : {}),
          preview: keysToPreview(choice, at),
          chat: isChatRow(option),
        })),
        picks: choice.multi ? { none: keysForPicks(choice, [], TYPED), each: all.map((at) => keysForPicks(choice, [at], TYPED)), every: keysForPicks(choice, all, TYPED) } : undefined,
        advance: advanceIndex(choice),
        echo: echoIndex(choice),
        nextRow: nextRowIndex(choice),
      };
    }
  }
  return { typed: TYPED, note: NOTE, screens };
}
