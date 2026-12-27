import { describe, expect, it } from "vitest";
import { COMMON, emojiMatches, findEmoji } from "./emoji";
import { insertMention } from "./mentions";
import rows from "./vendor/gemoji.json";

describe("findEmoji", () => {
  it("opens on :sm at the start, after a space, and after a newline", () => {
    expect(findEmoji(":sm", 3)).toEqual({ start: 0, end: 3, query: "sm" });
    expect(findEmoji("nice :sm", 8)).toEqual({ start: 5, end: 8, query: "sm" });
    expect(findEmoji("first\n:sm", 9)).toEqual({ start: 6, end: 9, query: "sm" });
  });

  it("stays shut for a time and a URL", () => {
    expect(findEmoji("10:30", 5)).toBeNull();
    expect(findEmoji("meet at 10:30", 13)).toBeNull();
    expect(findEmoji("https://", 8)).toBeNull();
    expect(findEmoji("see https://example.com", 23)).toBeNull();
  });

  it("stays shut for a bare colon, one letter, and a typed smiley", () => {
    expect(findEmoji("note:", 5)).toBeNull();
    expect(findEmoji(":", 1)).toBeNull();
    expect(findEmoji(":D", 2)).toBeNull();
    expect(findEmoji("ok :)", 5)).toBeNull();
    expect(findEmoji("a:sm", 4)).toBeNull();
  });

  it("closes once a space follows the shortcode", () => {
    expect(findEmoji(":smile done", 11)).toBeNull();
  });

  it("takes the whole token when the caret is inside it", () => {
    expect(findEmoji(":sparkles later", 4)).toEqual({ start: 0, end: 9, query: "spa" });
  });
});

describe("emojiMatches", () => {
  it("offers sparkles first for :spark", () => {
    expect(emojiMatches("spark")[0]).toEqual({ emoji: "✨", name: "sparkles" });
  });

  it("puts an exact name first", () => {
    expect(emojiMatches("sparkle")[0]?.name).toBe("sparkle");
  });

  it("finds a later word of a shortcode after the prefix matches", () => {
    const names = emojiMatches("check", 50).map((match) => match.name);
    expect(names).toContain("white_check_mark");
    expect(names.indexOf("white_check_mark")).toBeGreaterThan(names.indexOf("checkered_flag"));
  });

  it("is case blind, caps the list, and offers nothing for an unknown name", () => {
    expect(emojiMatches("SPARK")[0]?.name).toBe("sparkles");
    expect(emojiMatches("s").length).toBe(8);
    expect(emojiMatches("zzqq")).toEqual([]);
  });

  it("lists each emoji once", () => {
    const glyphs = emojiMatches("thumbs", 50).map((match) => match.emoji);
    expect(new Set(glyphs).size).toBe(glyphs.length);
  });
});

describe("the vendored data", () => {
  it("names every common shortcode the ranking leans on", () => {
    const names = new Set((rows as string[][]).flatMap(([, ...aliases]) => aliases));
    for (const name of COMMON) expect(names).toContain(name);
  });
});

describe("inserting an emoji", () => {
  it("swaps :spark for the glyph and a space", () => {
    const token = findEmoji("so :spark", 9);
    expect(token).not.toBeNull();
    expect(insertMention("so :spark", token!, "✨")).toEqual({ text: "so ✨ ", caret: 5 });
  });
});
