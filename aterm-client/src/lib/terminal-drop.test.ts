import { describe, expect, it, vi } from "vitest";
import { dropOnShell, shellQuote, type ShellHost } from "./terminal-drop";

const file = (name: string, size = 3) => new File([new Uint8Array(size)], name, { type: "application/octet-stream" });
const host = (path: (name: string) => string = (name) => `/run/images/shell-1/ab12-${name}`) => {
  const input = vi.fn<(id: string, data: string) => void>();
  const upload = vi.fn(async (_id: string, source: { name: string; size: number }, progress: (sent: number) => void) => {
    progress(source.size);
    return path(source.name);
  });
  const shell: ShellHost = { files: { maxBytes: 100, upload }, input };
  return { shell, input, upload };
};

describe("shellQuote", () => {
  it("holds a path with spaces, quotes and shell characters as one word", () => {
    expect(shellQuote("/a b/c.txt")).toBe("'/a b/c.txt'");
    expect(shellQuote("/x/it's$(id)`;&|.txt")).toBe("'/x/it'\\''s$(id)`;&|.txt'");
  });
});

describe("dropOnShell", () => {
  it("types the quoted path as one input, with no Enter", async () => {
    const { shell, input } = host((name) => `/run/my images/${name}`);
    const said: string[] = [];
    await dropOnShell(shell, "terminal-ab12", [file("a b.txt")], (words) => said.push(words));
    expect(input).toHaveBeenCalledTimes(1);
    expect(input).toHaveBeenCalledWith("terminal-ab12", "'/run/my images/a b.txt'");
    expect(input.mock.calls[0]![1]).not.toMatch(/[\r\n]/);
    expect(said.at(-1)).toBe("");
  });

  it("types several files on one line, in the order dropped", async () => {
    const { shell, input } = host();
    await dropOnShell(shell, "terminal-ab12", [file("one.txt"), file("two.txt")], () => {});
    expect(input).toHaveBeenCalledWith("terminal-ab12", "'/run/images/shell-1/ab12-one.txt' '/run/images/shell-1/ab12-two.txt'");
  });

  it("types nothing and says why when the host refuses", async () => {
    const { shell, input, upload } = host();
    upload.mockRejectedValueOnce(new Error("The host's disk has no room for that file."));
    const said: string[] = [];
    await dropOnShell(shell, "terminal-ab12", [file("a.txt")], (words) => said.push(words));
    expect(input).not.toHaveBeenCalled();
    expect(said.at(-1)).toBe("The host's disk has no room for that file.");
  });

  it("types nothing for a path that holds a control character", async () => {
    const { shell, input } = host((name) => `/run/${name}\n`);
    const said: string[] = [];
    await dropOnShell(shell, "terminal-ab12", [file("a.txt")], (words) => said.push(words));
    expect(input).not.toHaveBeenCalled();
    expect(said.at(-1)).toContain("was not typed");
  });

  it("names a file the host cannot take, and uploads nothing", async () => {
    const { shell, input, upload } = host();
    const said: string[] = [];
    await dropOnShell(shell, "terminal-ab12", [file("big.zip", 101)], (words) => said.push(words));
    expect(upload).not.toHaveBeenCalled();
    expect(input).not.toHaveBeenCalled();
    expect(said.at(-1)).toBe("big.zip is 101 B, over the 100 B this host takes.");
  });

  it("says a host without file upload needs a newer Treehouse", async () => {
    const input = vi.fn();
    const said: string[] = [];
    await dropOnShell({ input }, "terminal-ab12", [file("a.txt")], (words) => said.push(words));
    expect(input).not.toHaveBeenCalled();
    expect(said.at(-1)).toContain("needs a newer Treehouse");
  });
});
