import { describe, expect, it } from "vitest";
import { channelMatches, findChannel, withChannelRefs } from "./channels";

const channel = (id: string, name: string, server: string) => ({ id, name, server, url: `https://discord.com/channels/${server}/${id}` });
const CHANNELS = [channel("2", "eco-trade", "a"), channel("1", "eco-news", "a"), channel("3", "general", "a"), channel("4", "general", "b")];

describe("findChannel", () => {
  it("opens on a # that starts a word, and nowhere else", () => {
    expect(findChannel("post in #ec", 11)).toMatchObject({ start: 8, query: "ec" });
    expect(findChannel("C#", 2)).toBeNull();
    expect(findChannel("https://example.test/#frag", 26)).toBeNull();
    expect(findChannel("# heading", 9)).toBeNull();
  });
});

describe("channelMatches", () => {
  it("offers every channel the prefix starts, across servers, in name order", () => {
    expect(channelMatches(CHANNELS, "ECO").map((each) => each.id)).toEqual(["1", "2"]);
    expect(channelMatches(CHANNELS, "g").map((each) => each.server)).toEqual(["a", "b"]);
  });
});

describe("withChannelRefs", () => {
  const none = new Map<string, string>();

  it("names the channel id and link once for each channel written", () => {
    expect(withChannelRefs("see #eco-news, then #eco-news.", CHANNELS, none)).toBe(
      "see #eco-news, then #eco-news.\n\n[#eco-news is Discord channel 1 on a: https://discord.com/channels/a/1]",
    );
  });

  it("takes the picked one of a shared name, and guesses neither unpicked", () => {
    expect(withChannelRefs("#general", CHANNELS, new Map([["general", "4"]]))).toContain("Discord channel 4 on b");
    expect(withChannelRefs("#general", CHANNELS, none)).toBe("#general");
  });

  it.each(["!grep '#eco-news'", "/clear #eco-news", "run `#eco-news`", "```\n#eco-news\n```", "#eco-newsroom"])("leaves %j alone", (text) => {
    expect(withChannelRefs(text, CHANNELS, none)).toBe(text);
  });
});
