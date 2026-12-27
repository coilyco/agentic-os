import { describe, expect, it } from "vitest";
import { pageShown, withPageRef } from "./page-shown";
import type { ToolStep } from "./transcript";

const id = "pg_abcdefghijklmnopqrst";
const step = (name: string, output: string, extra: Partial<ToolStep> = {}): ToolStep => ({ name, class: "mcp", summary: name, output, ...extra });

describe("a page a step showed", () => {
  it("is found in what the page tools print", () => {
    expect(pageShown(step("mcp__treehouse__publish_page", `published ${id}, 1 files, 40 bytes\nhttps://example.invalid/?page=${id}`))).toEqual({ kind: "published", id });
    expect(pageShown(step("mcp__treehouse__host_page", `hosted ${id}, shown to 0 clients`))).toEqual({ kind: "hosted", id });
  });

  it("is found from the CLI, a cd in front or not", () => {
    const shell = step("Bash", `published ${id}, 1 files, 40 bytes`, { class: "shell", summary: "treehouse page publish a.html", fullSummary: "cd /w && treehouse page publish a.html" });
    expect(pageShown(shell)).toEqual({ kind: "published", id });
  });

  it("is not a line some other step printed", () => {
    const line = `hosted ${id}, shown to 0 clients`;
    expect(pageShown(step("Bash", line, { class: "shell", summary: "grep hosted log.txt" }))).toBeNull();
    expect(pageShown(step("Read", line, { class: "read" }))).toBeNull();
    expect(pageShown(step("mcp__treehouse__publish_page", "Error: the page is too large"))).toBeNull();
  });
});

describe("the reference on a reply", () => {
  it("goes first, on its own line", () => {
    expect(withPageRef("the second row is wrong", "Parity gaps")).toBe("re: Parity gaps\nthe second row is wrong");
    expect(withPageRef("", "Parity gaps")).toBe("re: Parity gaps");
  });

  it("leaves a shell line and a slash command as typed", () => {
    expect(withPageRef("!ls", "Parity gaps")).toBeNull();
    expect(withPageRef("/clear", "Parity gaps")).toBeNull();
  });

  it("strips control characters from the title", () => {
    expect(withPageRef("ok", "a\x1b[201~\r\nb")).toBe("re: a [201~ b\nok");
  });
});
