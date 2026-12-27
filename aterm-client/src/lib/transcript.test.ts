import { describe, expect, it } from "vitest";
import { decodeItem, decodeReply, mayClear, mergeItems, parseBash, peerMessage, refusalText, rowsFor, withoutThinking, type TranscriptItem } from "./transcript";

const turn: TranscriptItem[] = [
  { id: "1", kind: "prompt", text: "Why does the wrapped row hide the stripe?" },
  { id: "2", kind: "reply", text: "I will read the component first." },
  { id: "3", kind: "tool", tool: { name: "Read", class: "read", summary: "Read Terminal.svelte", output: "a\nb\nc\nd\ne", ok: true } },
  { id: "4", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran just gate", output: "0 errors\n847 passed\n", ok: false, truncated: true } },
  { id: "5", kind: "reply", text: "The stripe was placed by row number.", complete: true },
  { id: "6", kind: "note", text: "Context compacted." },
];

describe("what each level shows", () => {
  it("shows Focus as the prompt, one line per tool and the final reply, with no result text", () => {
    const rows = rowsFor(turn, "focus");
    expect(rows.map((row) => row.key)).toEqual(["1", "3", "4", "5"]);
    expect(rows.filter((row) => row.kind === "tool").every((row) => row.kind === "tool" && row.lines.length === 0 && row.hidden === 0)).toBe(true);
  });

  it("keeps every reply and three lines of each result in Default, and says how many it cut", () => {
    const rows = rowsFor(turn, "default");
    expect(rows.map((row) => row.key)).toEqual(["1", "2", "3", "4", "5", "6"]);
    const read = rows.find((row) => row.key === "3");
    expect(read).toMatchObject({ kind: "tool", lines: ["a", "b", "c"], hidden: 2 });
  });

  it("keeps every line in Verbose, and what the daemon cut stays marked", () => {
    const rows = rowsFor(turn, "verbose");
    expect(rows.find((row) => row.key === "3")).toMatchObject({ lines: ["a", "b", "c", "d", "e"], hidden: 0 });
    expect(rows.find((row) => row.key === "4")).toMatchObject({ lines: ["0 errors", "847 passed"], ok: false, cut: true });
  });

  it("takes the last reply of each turn in Focus, so an earlier turn keeps its own", () => {
    const two: TranscriptItem[] = [
      ...turn,
      { id: "7", kind: "prompt", text: "And the links?" },
      { id: "8", kind: "reply", text: "Mapped from the text under the finger." },
    ];
    expect(rowsFor(two, "focus").map((row) => row.key)).toEqual(["1", "3", "4", "5", "7", "8"]);
  });

  it("shows nothing for an empty transcript", () => {
    expect(rowsFor([], "focus")).toEqual([]);
  });

  it("reads a shell step as Shell at every level, and Verbose keeps the whole command with its cd (COI-4093, COI-3738)", () => {
    const wire = [
      { id: "a", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran python3 -c x", full_summary: "Ran cd /tmp/s; python3 -c x" } },
      { id: "b", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran just test", full_summary: "Ran cd /tmp/s && just test" } },
      { id: "c", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran go test", full_summary: 'Ran cd "/a b" && cd c && go test' } },
      { id: "d", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran cd /tmp/s" } },
      { id: "e", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran just gate" } },
    ];
    const items = wire.map(decodeItem).filter((item): item is TranscriptItem => item !== null);
    const summaries = (level: "focus" | "default" | "verbose") => rowsFor(items, level).map((row) => row.kind === "tool" && row.summary);
    for (const level of ["focus", "default", "verbose"] as const) expect(summaries(level), level).toEqual(Array(5).fill("Shell"));
    const commands = (level: "focus" | "default" | "verbose") => rowsFor(items, level).map((row) => row.kind === "tool" && row.command);
    expect(commands("focus"), "no command on a Focus line").toEqual(Array(5).fill(undefined));
    expect(commands("default")).toEqual(Array(5).fill(undefined));
    expect(commands("verbose")).toEqual(["cd /tmp/s; python3 -c x", "cd /tmp/s && just test", 'cd "/a b" && cd c && go test', "cd /tmp/s", "just gate"]);
  });

  it("leaves every other tool step's label as the daemon wrote it", () => {
    const read = decodeItem({ id: "r", kind: "tool", tool: { name: "Read", class: "read", summary: "Read Terminal.svelte" } })!;
    const skill = decodeItem({ id: "s", kind: "tool", tool: { name: "Skill", class: "other", summary: "Skill" } })!;
    expect(rowsFor([read, skill], "focus").map((row) => row.kind === "tool" && row.summary)).toEqual(["Read Terminal.svelte", "Skill"]);
  });
});

describe("reading a reply off the wire", () => {
  it("drops an item with no id or an unknown kind, so one odd line never breaks the view", () => {
    expect(decodeItem({ kind: "reply", text: "x" })).toBeNull();
    expect(decodeItem({ id: "1", kind: "thinking" })).toBeNull();
    expect(decodeItem("nope")).toBeNull();
    expect(decodeItem({ id: "1", kind: "reply", text: "hi", at: "2026-11-10T21:00:00Z" })).toMatchObject({ id: "1", at: Date.parse("2026-11-10T21:00:00Z") });
  });

  it("reads a tool step's snake case fields and falls back to its name for a missing summary", () => {
    const item = decodeItem({ id: "9", kind: "tool", tool: { name: "Bash", output: "ok", output_bytes: 2, truncated: true } });
    expect(item).toMatchObject({ tool: { name: "Bash", class: "other", summary: "Bash", outputBytes: 2, truncated: true } });
  });

  it("reads a tool's class and an edit's counts, and an unknown class as other", () => {
    expect(decodeItem({ id: "1", kind: "tool", tool: { name: "Edit", class: "edit", summary: "Edited a.go +12 -3", diff: { files: 1, added: 12, removed: 3 } } })).toMatchObject({ tool: { class: "edit", diff: { files: 1, added: 12, removed: 3 } } });
    expect(decodeItem({ id: "1", kind: "tool", tool: { name: "X", class: "teleport" } })).toMatchObject({ tool: { class: "other" } });
    expect(decodeItem({ id: "1", kind: "tool", tool: { name: "X", diff: { files: 1 } } })?.tool?.diff).toBeUndefined();
  });

  it("reads who a peer item came from", () => {
    expect(decodeItem({ id: "3", kind: "peer", text: "x", from: { role: "eng-platform", identity: "Beetle-Ox" } })).toMatchObject({ from: { role: "eng-platform", identity: "Beetle-Ox" } });
    expect(decodeItem({ id: "3", kind: "peer", text: "x", from: { role: "eng-platform" } })?.from).toBeUndefined();
  });

  it("decodes a reply and survives a missing items list", () => {
    expect(decodeReply("s", { reader: "claude", items: [{ id: "1", kind: "prompt", text: "hi" }, { bad: true }], cursor: "c1", older: "o1", more: true })).toMatchObject({ reader: "claude", cursor: "c1", older: "o1", more: true, items: [{ id: "1" }] });
    expect(decodeReply("s", { reader: "codex", items: [] }).older).toBeUndefined();
    expect(decodeReply("s", {}).items).toEqual([]);
  });

  it("replaces an item in place when its id comes back, and appends new ones", () => {
    const merged = mergeItems([{ id: "1", kind: "reply", text: "so far" }], [{ id: "1", kind: "reply", text: "whole", complete: true }, { id: "2", kind: "prompt", text: "next" }]);
    expect(merged).toEqual([{ id: "1", kind: "reply", text: "whole", complete: true }, { id: "2", kind: "prompt", text: "next" }]);
  });

  it("says every refusal in words, and a reason it does not know in a plain sentence", () => {
    for (const reason of ["no_transcript", "ambiguous", "unreadable_format", "unsupported_harness", "passkey_required", "bad_cursor"]) expect(refusalText(reason)).not.toMatch(/_/);
    expect(refusalText("something_new")).toBe("The host would not send this seat's transcript.");
    expect(refusalText(undefined)).toBe("The host would not send this seat's transcript.");
  });
});

describe("peer messages", () => {
  const peer: TranscriptItem[] = [
    { id: "1", kind: "prompt", text: "Run the gate." },
    { id: "2", kind: "reply", text: "Gate is green.", complete: true },
    { id: "3", kind: "peer", text: "[from eng-platform Beetle-Ox] Is the frame fixed?" },
    { id: "4", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran git log" }, for: "3" },
    { id: "5", kind: "reply", text: "Yes, it is fixed.", complete: true, for: "3" },
    { id: "6", kind: "prompt", text: "Thanks." },
    { id: "7", kind: "reply", text: "Welcome.", complete: true },
  ];

  it("shows another seat's message at every level, without its stamp, and the turn that answers it (COI-4091)", () => {
    expect(rowsFor(peer, "focus").map((row) => row.key)).toEqual(["1", "2", "3", "4", "5", "6", "7"]);
    for (const level of ["default", "verbose"] as const) expect(rowsFor(peer, level).map((row) => row.key), level).toEqual(["1", "2", "3", "4", "5", "6", "7"]);
    const row = rowsFor(peer, "focus").find((each) => each.key === "3");
    expect(row).toMatchObject({ kind: "peer", text: "Is the frame fixed?", from: { role: "eng-platform", identity: "Beetle-Ox" } });
  });

  it("opens a turn on a peer message, so Focus keeps only that turn's last reply", () => {
    const busy: TranscriptItem[] = [
      { id: "1", kind: "peer", text: "[from eng-platform Beetle-Ox] Check the frame." },
      { id: "2", kind: "reply", text: "Looking.", complete: true, for: "1" },
      { id: "3", kind: "reply", text: "The frame is fixed.", complete: true, for: "1" },
    ];
    expect(rowsFor(busy, "focus").map((row) => row.key)).toEqual(["1", "3"]);
  });

  it("names the sender the daemon gave over the stamp's", () => {
    expect(peerMessage({ id: "1", kind: "peer", text: "[from x y] hi", from: { role: "eng-platform", identity: "Beetle-Ox" } })).toEqual({ from: { role: "eng-platform", identity: "Beetle-Ox" }, text: "hi" });
    expect(peerMessage({ id: "1", kind: "peer", text: "no stamp" })).toEqual({ text: "no stamp" });
  });

  it("decodes the peer kind, the answer link and the shared mark", () => {
    expect(decodeItem({ id: "3", kind: "peer", text: "x" })).toMatchObject({ kind: "peer" });
    expect(decodeItem({ id: "4", kind: "reply", text: "y", for: "3", shared: true })).toMatchObject({ for: "3", shared: true });
    expect(decodeItem({ id: "4", kind: "reply", text: "y", shared: "yes" })?.shared).toBeUndefined();
  });
});

describe("text the host cut", () => {
  it("carries the cut flag to the row, so the view can say so", () => {
    const rows = rowsFor([{ id: "1", kind: "prompt", text: "a" }, { id: "2", kind: "reply", text: "b", truncated: true }], "verbose");
    expect(rows.map((row) => (row.kind === "tool" ? false : row.cut))).toEqual([false, true]);
    expect(decodeItem({ id: "2", kind: "reply", text: "b", truncated: true, text_bytes: 99 })).toMatchObject({ truncated: true });
  });
});

describe("a model's own reasoning in a reply", () => {
  const think = (id: string, text: string): TranscriptItem => ({ id, kind: "reply", text, complete: true });
  it("is cut out of the text, including one that was never closed", () => {
    expect(withoutThinking("<think>plan the answer</think>Here it is.")).toBe("Here it is.");
    expect(withoutThinking("Before <think>a</think> middle <think>b</think>after")).toBe("Before  middle after");
    expect(withoutThinking("Answer<think>half a thought")).toBe("Answer");
    expect(withoutThinking("<think>only thought</think>")).toBe("");
  });

  it("stays in Verbose and leaves Focus and Default, and a reply that was all thought draws nothing", () => {
    const items: TranscriptItem[] = [{ id: "p", kind: "prompt", text: "Hi" }, think("a", "<think>hmm</think>Real answer."), think("b", "<think>only this</think>")];
    expect(rowsFor(items, "verbose").filter((row) => row.kind === "reply").map((row) => (row as { text: string }).text)).toEqual(["<think>hmm</think>Real answer.", "<think>only this</think>"]);
    for (const level of ["focus", "default"] as const) {
      expect(rowsFor(items, level).filter((row) => row.kind === "reply").map((row) => (row as { text: string }).text), level).toEqual(["Real answer."]);
    }
  });
});

describe("mayClear", () => {
  it("retries a refusal that can clear and gives up on a format it cannot read", () => {
    expect(mayClear("passkey_required")).toBe(true);
    expect(mayClear("no_transcript")).toBe(true);
    expect(mayClear("unreadable_format")).toBe(false);
    expect(mayClear("unsupported_harness")).toBe(false);
  });
});

describe("a step that shared a file", () => {
  const turn: TranscriptItem[] = [
    { id: "p1", kind: "prompt", text: "Show me the banner." },
    { id: "t1", kind: "tool", at: 1000, tool: { name: "mcp__treehouse__show_media", class: "mcp", summary: "Called treehouse.show_media", output: 'image "banner.png", 51234 bytes, shown to 2 clients', ok: true } },
    { id: "t2", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran ls", output: "banner.png", ok: true } },
  ];

  it("carries what it shared at every level, Focus included", () => {
    for (const level of ["focus", "default", "verbose"] as const) {
      const rows = rowsFor(turn, level);
      expect(rows.find((row) => row.key === "t1")).toMatchObject({ shown: { kind: "image", name: "banner.png", size: 51234 }, at: 1000 });
      expect(rows.find((row) => row.key === "t2")).not.toHaveProperty("shown");
    }
  });
});

// COI-4149: the shape a real Claude Code transcript holds for a line Kai starts with "!".
describe("a shell line Kai ran", () => {
  const input = { id: "b1", kind: "prompt", text: "<bash-input> gcloud projects list</bash-input>", at: 1 } as const;
  const output = { id: "b2", kind: "prompt", text: "<bash-stdout>PROJECT_ID  NAME\ncoilyco  coilyco\na\nb\nc</bash-stdout><bash-stderr>warn one</bash-stderr>", at: 2 } as const;

  it("reads the command, the output and the errors, and nothing in words a person typed", () => {
    expect(parseBash(input.text)).toEqual({ command: "gcloud projects list" });
    expect(parseBash(output.text)).toEqual({ stdout: "PROJECT_ID  NAME\ncoilyco  coilyco\na\nb\nc", stderr: "warn one" });
    expect(parseBash(`${input.text}\n${output.text}`)).toMatchObject({ command: "gcloud projects list", stderr: "warn one" });
    expect(parseBash("run <bash-input>ls</bash-input> for me")).toBeUndefined();
    expect(parseBash("! gcloud projects list")).toBeUndefined();
  });

  it("draws the command and its output as one entry, without the tags", () => {
    const rows = rowsFor([input, output], "default");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ key: "b1", kind: "shell", command: "gcloud projects list", lines: ["PROJECT_ID  NAME", "coilyco  coilyco", "a"], errors: ["warn one"], hidden: 2 });
    expect(JSON.stringify(rows)).not.toContain("bash-");
  });

  it("keeps the command alone in Focus and every line in Verbose", () => {
    expect(rowsFor([input, output], "focus")[0]).toMatchObject({ kind: "shell", command: "gcloud projects list", lines: [], errors: [], hidden: 0 });
    expect(rowsFor([input, output], "verbose")[0]).toMatchObject({ lines: ["PROJECT_ID  NAME", "coilyco  coilyco", "a", "b", "c"], hidden: 0 });
  });

  it("shows a command whose output has not arrived, and an output with no command before it", () => {
    expect(rowsFor([input], "default")).toMatchObject([{ kind: "shell", command: "gcloud projects list", lines: [] }]);
    expect(rowsFor([output], "default")).toMatchObject([{ key: "b2", kind: "shell", lines: ["PROJECT_ID  NAME", "coilyco  coilyco", "a"] }]);
  });

  it("does not open a turn for the output, so the reply after it still ends the turn in Focus", () => {
    const reply: TranscriptItem = { id: "r1", kind: "reply", text: "Two projects.", complete: true };
    expect(rowsFor([input, output, reply], "focus").map((row) => row.key)).toEqual(["b1", "r1"]);
  });
});
