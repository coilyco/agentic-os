// `:` completion in the composer: which emoji a typed shortcode offers. The data is
// gemoji, vendored and pinned by scripts/vendor_emoji.py, so nothing is fetched at
// runtime. The token and insert edit are the `@` ones in mentions.ts.
import rows from "./vendor/gemoji.json";
import type { Mention } from "./mentions";

export interface EmojiMatch {
  emoji: string;
  /** The shortcode that matched, without colons. */
  name: string;
}

const TABLE = rows as string[][];

// A hand-picked order for ties, so `:spark` offers sparkles before sparkler. Not a
// measured popularity list: gemoji carries none.
export const COMMON = [
  "+1", "-1", "heart", "joy", "smile", "slightly_smiling_face", "grin", "sweat_smile", "rofl", "wink", "blush", "thinking",
  "eyes", "fire", "sparkles", "tada", "rocket", "100", "white_check_mark", "x", "warning", "pray", "clap", "raised_hands",
  "wave", "muscle", "ok_hand", "heart_eyes", "sob", "cry", "sunglasses", "upside_down_face", "star", "bulb", "bug", "zap",
  "memo", "lock", "construction", "hourglass", "coffee", "point_up", "point_right", "shrug", "facepalm", "skull",
];
const RANK = new Map(COMMON.map((name, index) => [name, index]));

/** The `:shortcode` at the caret, or null. The `:` opens the text or follows a space,
 * with two or more name characters after it, so `10:30` and `https://` never open. */
export function findEmoji(text: string, caret: number): Mention | null {
  const match = /(^|\s):([a-z0-9_+-]{2,})$/i.exec(text.slice(0, caret));
  if (!match) return null;
  const query = match[2] ?? "";
  const rest = /^[a-z0-9_+-]*/i.exec(text.slice(caret));
  return { start: caret - query.length - 1, end: caret + (rest ? rest[0].length : 0), query };
}

/** Emoji by name prefix, then by a later word (`:check` finds white_check_mark). An
 * exact name leads, then COMMON, then gemoji's Unicode order. One row per emoji. */
export function emojiMatches(query: string, limit = 8): EmojiMatch[] {
  const prefix = query.toLowerCase();
  const found: { match: EmojiMatch; tier: number; rank: number; order: number }[] = [];
  TABLE.forEach(([emoji, ...names], order) => {
    let best: { name: string; tier: number; rank: number } | null = null;
    for (const name of names) {
      const tier = name === prefix ? 0 : name.startsWith(prefix) ? 1 : name.includes(`_${prefix}`) ? 2 : -1;
      if (tier < 0) continue;
      const rank = RANK.get(name) ?? COMMON.length;
      if (!best || tier < best.tier || (tier === best.tier && rank < best.rank)) best = { name, tier, rank };
    }
    if (best && emoji) found.push({ match: { emoji, name: best.name }, tier: best.tier, rank: best.rank, order });
  });
  found.sort((a, b) => a.tier - b.tier || a.rank - b.rank || a.order - b.order);
  return found.slice(0, limit).map((entry) => entry.match);
}
