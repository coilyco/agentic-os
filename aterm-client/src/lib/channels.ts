// `#` completion in the composer: which Discord channels a typed prefix offers, and the
// lines that tell the seat which channel each `#name` in a sent message means.
import type { DiscordChannel } from "./protocol";
import type { Mention } from "./mentions";

/** The `#token` the caret is in, or null. `C#` and a URL's `#` open nothing. */
export function findChannel(text: string, caret: number): Mention | null {
  const match = /(^|\s)#([^\s#]*)$/.exec(text.slice(0, caret));
  if (!match) return null;
  const query = match[2] ?? "";
  const rest = /^[^\s]*/.exec(text.slice(caret));
  return { start: caret - query.length - 1, end: caret + (rest ? rest[0].length : 0), query };
}

export function channelMatches(channels: readonly DiscordChannel[], query: string): DiscordChannel[] {
  const prefix = query.toLowerCase();
  return channels.filter((each) => each.name.toLowerCase().startsWith(prefix)).sort((a, b) => a.name.localeCompare(b.name) || a.server.localeCompare(b.server));
}

/** The message with a line per channel it names. A name two servers share counts only
 * for the one picked, so a seat is never told a guess. Commands pass untouched. */
export function withChannelRefs(text: string, channels: readonly DiscordChannel[], picked: ReadonlyMap<string, string>): string {
  if (/^[!/]/.test(text)) return text;
  const prose = text.replace(/```[\s\S]*?(```|$)|`[^`\n]*`/g, " ");
  const names = new Set([...prose.matchAll(/(?:^|\s)#([^\s#.,;:!?()[\]]+)/g)].map((match) => match[1]!));
  const lines = [...names].flatMap((name) => {
    const named = channels.filter((each) => each.name === name);
    const meant = named.find((each) => each.id === picked.get(name)) ?? (named.length === 1 ? named[0] : undefined);
    return meant ? [`[#${name} is Discord channel ${meant.id} on ${meant.server}: ${meant.url}]`] : [];
  });
  return lines.length ? `${text}\n\n${lines.join("\n")}` : text;
}
