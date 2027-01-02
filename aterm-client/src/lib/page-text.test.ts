// @vitest-environment jsdom
import { expect, it } from "vitest";
import { chunkText, pageText } from "./page-text";

it("reads a page's words in order and leaves out scripts, styles and hidden parts", () => {
  const html = `<html><head><title>T</title><style>p{color:red}</style></head><body>
    <h1>Launch plan</h1><p>Three steps.<br>Then <b>go</b>.</p>
    <script>alert(1)</script><div hidden>secret</div><div aria-hidden="true">also</div>
    <ul><li>one</li><li>two</li></ul></body></html>`;
  expect(pageText(html)).toBe("Launch plan\n\nThree steps.\nThen go.\n\none\n\ntwo");
});

it("is empty for a page with no words", () => {
  expect(pageText("<html><body><script>x()</script><img src=a.png></body></html>")).toBe("");
});

it("cuts at sentence ends under the cap, and never loses a word", () => {
  const text = "One two three. Four five six. Seven eight nine.";
  const pieces = chunkText(text, 20);
  expect(pieces.every((each) => each.length <= 20)).toBe(true);
  expect(pieces.join(" ").replace(/\s+/g, " ")).toBe(text);
});

it("splits one over-long sentence at spaces and keeps paragraphs apart", () => {
  const long = Array.from({ length: 30 }, (_, i) => `word${i}`).join(" ");
  const pieces = chunkText(long, 40);
  expect(pieces.length).toBeGreaterThan(3);
  expect(pieces.every((each) => each.length <= 40)).toBe(true);
  expect(pieces.join(" ")).toBe(long);
  expect(chunkText("First.\n\nSecond.", 100)).toEqual(["First.\n\nSecond."]);
});
