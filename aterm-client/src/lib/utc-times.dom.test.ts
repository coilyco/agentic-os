// The converter on a real DOM: what shows, what a copy reads, and what a tap does.
import { mount, unmount } from "svelte";
import { beforeEach, describe, expect, it } from "vitest";

import Markdown from "../components/Markdown.svelte";

import { splitUtc, watchUtc } from "./utc-times.js";
import { UTC_SCRIPT } from "./utc-page";

const west = { timeZone: "America/Los_Angeles", locale: "en-US" };
const sent = Date.parse("2026-12-20T06:40:00Z");
const settled = () => new Promise((done) => setTimeout(done, 0));
const times = () => [...document.querySelectorAll<HTMLElement>(".utc")];

beforeEach(() => {
  document.head.innerHTML = "";
  document.body.innerHTML = '<p id="a">Result after 17:00Z.</p><pre>17:00Z</pre><p data-utc="keep">17:00Z</p><button>at 17:00Z</button>';
  watchUtc(document, sent, west);
});

describe("watchUtc", () => {
  it("shows local words and keeps the UTC as the text", () => {
    const [time] = times();
    expect(time!.dataset.local).toBe("Sun 09:00 PST");
    expect(time!.title).toBe("17:00Z");
    expect(document.getElementById("a")!.textContent).toBe("Result after 17:00Z.");
    // The pre and the kept paragraph stay as written.
    expect(times()).toHaveLength(2);
  });

  it("swaps to UTC on a tap and back, and leaves a tap inside a button to the button", () => {
    const [time, inButton] = times();
    time!.click();
    expect(time!.hasAttribute("data-raw")).toBe(true);
    expect(time!.title).toBe("Sun 09:00 PST");
    time!.click();
    expect(time!.hasAttribute("data-raw")).toBe(false);
    inButton!.click();
    expect(inButton!.hasAttribute("data-raw")).toBe(false);
  });

  it("converts what the page writes later", async () => {
    document.getElementById("a")!.textContent = "Now 15:30-17:30Z";
    await settled();
    expect(times()[0]!.dataset.local).toBe("Sun 07:30-09:30 PST");
    expect(document.getElementById("a")!.textContent).toBe("Now 15:30-17:30Z");
  });

  it("the injected script parses as a classic script", () => {
    expect(() => new Function(UTC_SCRIPT)).not.toThrow();
  });
});

describe("a message's markdown", () => {
  // Each block and cell must pass on the message's time, not its own place in a list.
  it("dates a bare time from when the message was written, in every block", () => {
    const at = Date.parse("2026-03-02T16:00:00Z");
    const target = document.createElement("div");
    document.body.append(target);
    const view = mount(Markdown, { target, props: { source: "17:00Z\n\n# 17:00Z\n\n- `17:00Z`\n\n| a |\n| - |\n| 17:00Z |", at } });
    const expected = splitUtc("17:00Z", at)[0]!.local;
    const shown = [...target.querySelectorAll<HTMLElement>(".utc")].map((time) => time.dataset.local);
    // A reader in UTC sees the words as written.
    expect(shown).toEqual(expected === undefined ? [] : [expected, expected, expected, expected]);
    void unmount(view);
  });
});
