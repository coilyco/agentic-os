import { describe, expect, it } from "vitest";
import { asMarkdown, decodeFile, decodeRepos, SeatFileRefused } from "./seat-files";

describe("decodeRepos", () => {
  it("reads an absent `repos` as none, and drops a repo with no files", () => {
    expect(decodeRepos({ type: "seat_files" })).toEqual([]);
    expect(decodeRepos({ repos: [{ repo: "acme/empty" }] })).toEqual([]);
  });

  it("keeps the branch only when there is one", () => {
    const files = [{ path: "AGENTS.md", size: 9 }];
    expect(decodeRepos({ repos: [{ repo: "acme/widgets", branch: "main", files }, { repo: "acme/detached", files }] })).toEqual([
      { repo: "acme/widgets", branch: "main", files },
      { repo: "acme/detached", files },
    ]);
  });
});

describe("decodeFile", () => {
  it("reads an empty file, whose text is left off the wire", () => {
    expect(decodeFile({ repo: "acme/widgets", path: "AGENTS.md" })).toEqual({ repo: "acme/widgets", path: "AGENTS.md", text: "", redacted: false });
  });

  it("refuses an answer that names no file", () => {
    expect(() => decodeFile({ text: "words" })).toThrow("held no file");
  });
});

describe("asMarkdown", () => {
  it("fences front matter so its indentation stays", () => {
    expect(asMarkdown("---\nward:\n  workflow: x\n---\n# Title")).toBe("```\nward:\n  workflow: x\n```\n# Title");
  });

  it("leaves a rule further down alone", () => {
    expect(asMarkdown("# Title\n\n---\n\nmore")).toBe("# Title\n\n---\n\nmore");
  });
});

it("has words for a reason it does not know", () => {
  expect(new SeatFileRefused("something_new").message).toBe("The host would not send that file.");
});
