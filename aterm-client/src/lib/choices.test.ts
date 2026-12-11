import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { advanceIndex, askAnswer, choiceFromAsk, type Choice, choiceKey, detectChoice, echoIndex, followReading, keysFor, keysForPicks, keysToPreview, nextRowIndex, sameCard, takesNote } from "./choices";

// Captured from Claude Code's workspace trust prompt in an aterm daemon session.
const trust = [
  "",
  "─────────────────────────────────────────────────────────────────",
  " Accessing workspace:",
  "",
  " /private/tmp/scratchpad/claude-fixture",
  "",
  " Quick safety check: Is this a project you created or one you trust? (Like your own code, a",
  " well-known open source project, or work from your team). If not, take a moment to review",
  " what's in this folder first.",
  "",
  " Claude Code'll be able to read, edit, and execute files here.",
  "",
  " Security guide",
  "",
  " ❯ No, exit",
  "   Yes, I trust this folder",
  "",
  " Enter to confirm · Esc to cancel",
  "",
  "",
];

// Claude Code 2.1.327 at 100 columns, run with a made-up API key (COI-3680).
// No real sign-in was made. Blank rows were not kept.
const securityNotes = [
  "       █████████                                        *",
  "      ██▄█████▄██                        *",
  "       █████████      *",
  ".......█ █   █ █..........................................",
  " Security notes:",
  " 1. Claude can make mistakes.",
  "    You're responsible for Claude's actions and should always",
  "    review them, especially when running code.",
  " 2. Due to prompt injection risks, only use it with code you trust",
  "    Learn more: https://code.claude.com/docs/en/security",
  " Press Enter to continue…",
];

// What a logged-out seat draws before its prompt. It is not a card.
const loginMethod = [
  " Claude Code can be used with your Claude subscription or billed based on API usage through your",
  " Console account.",
  " Select login method:",
  " ❯ 1. Claude account with subscription · Individual, Team, or Enterprise",
  "   2. Anthropic Console account · API usage billing",
  "   3. 3rd-party platform · Bedrock, Microsoft Foundry, Google Vertex AI",
];

// Captured from Claude Code v2.1.282 showing an AskUserQuestion menu.
const ask = [
  "❯ Use the AskUserQuestion tool once to ask me which accent color the aterm client should",
  "  use. Options: Purple (matches the brand mark), Teal (matches the sysadmin seats), Black",
  "─────────────────────────────────────────────────────────────────",
  " ☐ Accent",
  "",
  "Which accent color should the aterm client use?",
  "",
  "❯ 1. Purple",
  "     Matches the brand mark.",
  "  2. Teal",
  "     Matches the sysadmin seats.",
  "  3. Black",
  "     The quietest of the three.",
  "  4. Type something.",
  "─────────────────────────────────────────────────────────────────",
  "  5. Chat about this",
  "",
  "Enter to select · ↑/↓ to navigate · Esc to cancel",
  "",
];

describe("detectChoice", () => {
  it("reads Claude Code's AskUserQuestion menu", () => {
    const choice = detectChoice(ask);
    expect(choice?.header).toBe("Accent");
    expect(choice?.question).toBe("Which accent color should the aterm client use?");
    expect(choice?.options.map((option) => [option.label, option.description, option.freeText])).toEqual([
      ["Purple", "Matches the brand mark.", false],
      ["Teal", "Matches the sysadmin seats.", false],
      ["Black", "The quietest of the three.", false],
      ["Type something.", "", true],
      ["Chat about this", "", false],
    ]);
    expect(choice?.cursor).toBe(0);
  });

  it("reads Claude Code's trust prompt", () => {
    const choice = detectChoice(trust);
    expect(choice?.options.map((option) => option.label)).toEqual(["No, exit", "Yes, I trust this folder"]);
    expect(choice?.cursor).toBe(0);
    expect(choice?.cancellable).toBe(true);
    expect(choice?.question.split("\n\n")).toEqual([
      "Accessing workspace:",
      "/private/tmp/scratchpad/claude-fixture",
      "Quick safety check: Is this a project you created or one you trust? (Like your own code, a well-known open source project, or work from your team). If not, take a moment to review what's in this folder first.",
      "Claude Code'll be able to read, edit, and execute files here.",
      "Security guide",
    ]);
  });

  it("strips numbering and keeps option descriptions", () => {
    const choice = detectChoice([
      "Which color should the accent be?",
      "",
      "  1. Purple",
      "       Matches the brand mark.",
      "❯ 2. Teal",
      "       Matches the sysadmin seats.",
      "  3. Black",
      "",
      "Enter to select · ↑/↓ to navigate · Esc to cancel",
    ]);
    expect(choice?.options.map((option) => [option.label, option.description])).toEqual([
      ["Purple", "Matches the brand mark."],
      ["Teal", "Matches the sysadmin seats."],
      ["Black", ""],
    ]);
    expect(choice?.cursor).toBe(1);
    expect(choice?.question).toBe("Which color should the accent be?");
  });

  it("keeps a scrolled menu's marker out of the question", () => {
    const choice = detectChoice([" ☐ Accent", "", "Which accent?", "", "↑ 2. Teal", "❯ 3. Black", "  4. Type something.", "", "Enter to select · Esc to cancel"]);
    expect(choice?.question).toBe("Which accent?");
    expect(choice?.options.map((option) => option.label)).toEqual(["Black", "Type something."]);
  });

  it("ignores a shell prompt that uses the same glyph", () => {
    expect(detectChoice(["~/projects ❯ ls", "README.md", "~/projects ❯ "])).toBeNull();
  });

  it("needs a footer, so a stray list is not a menu", () => {
    expect(detectChoice(["❯ one", "  two"])).toBeNull();
  });
});

describe("keysFor", () => {
  it("moves down to the target and confirms", () => {
    const choice = detectChoice(trust)!;
    expect(keysFor(choice, 1)).toEqual(["\x1b[B", "\r"]);
    expect(keysFor(choice, 0)).toEqual(["\r"]);
  });

  it("types a free-text answer on its row before confirming", () => {
    const choice = detectChoice(ask)!;
    expect(keysFor(choice, 3, "Magenta")).toEqual(["\x1b[B\x1b[B\x1b[B", "Magenta", "\r"]);
  });
});

describe("choiceFromAsk", () => {
  it("adds a typed row for allow_other and keeps multi", () => {
    const choice = choiceFromAsk({
      id: "a", session: "s", header: "Sweep", question: "Which routes?",
      options: [{ label: "Qwen", description: "fast" }, { label: "Llama", description: "" }],
      allowOther: true, multi: true,
    });
    expect(choice.options.map((option) => [option.label, option.freeText])).toEqual([["Qwen", false], ["Llama", false], ["Type something.", true]]);
    expect(choice.multi).toBe(true);
    expect(choice.cancellable).toBe(true);
  });
});

describe("askAnswer", () => {
  const ask = {
    id: "a", session: "s", header: "", question: "Which?",
    options: [{ label: "Qwen", description: "" }, { label: "Llama", description: "" }, { label: "Hosted", description: "" }],
    allowOther: true, multi: true,
  };

  it("keeps the ask's own picks and sends Other as text only", () => {
    expect(askAnswer(ask, [0, 3], "Mistral")).toEqual({ picks: [0], text: "Mistral" });
  });

  it("sends a lone typed answer with no picks", () => {
    expect(askAnswer(ask, [3], "Mistral")).toEqual({ picks: [], text: "Mistral" });
  });

  it("drops text the ask did not allow", () => {
    expect(askAnswer({ ...ask, allowOther: false }, [1], "stray")).toEqual({ picks: [1] });
  });
});

describe("advanceIndex", () => {
  const option = (label: string, freeText = false) => ({ label, description: "", freeText });
  const menu = (labels: string[], multi = false) => ({ header: "", question: "", options: labels.map((label) => option(label)), cursor: 0, cancellable: true, multi });

  it("finds a harness's Next row wherever it sits", () => {
    expect(advanceIndex(menu(["[ ] Purple", "[ ] Teal", "Next", "Chat about this"]))).toBe(2);
    expect(advanceIndex(menu(["Submit answers", "Cancel"]))).toBe(0);
  });

  it("leaves ordinary options and multi cards alone", () => {
    expect(advanceIndex(menu(["Purple", "Teal"]))).toBe(-1);
    expect(advanceIndex(menu(["Next step", "Done later"]))).toBe(-1);
    expect(advanceIndex(menu(["Teal", "Next"], true))).toBe(-1);
  });
});

// Captured from Claude Code v2.1.318: a three-question dialog at 72 columns.
const RULE = "────────────────────────────────────────────────────────────────────────";
const tabs = "←  ☐ Accent  ☒ Routes  ☐ Name  ✔ Submit  →";
const multi = (cursorRow: "first" | "next", box = "[ ]") => [
  RULE,
  tabs,
  "",
  "Which routes do you want enabled?",
  "",
  `${cursorRow === "first" ? "❯" : " "} 1. ${box} Qwen`,
  "         Route requests to the Qwen model family.",
  "  2. [ ] Llama",
  "         Route requests to the Llama model family.",
  "  3. [ ] Frontier",
  "         Route requests to frontier Claude models.",
  "  4. [ ] Type something",
  cursorRow === "next" ? "❯    Next" : "     Next",
  RULE,
  "  5. Chat about this",
  "",
  "Enter to select · Tab/Arrow keys to navigate · Esc to cancel",
];
const review = [
  RULE,
  "←  ☒ Accent  ☒ Routes  ☒ Name  ✔ Submit  →",
  "",
  "Review your answers",
  "",
  " ● Which accent color do you want?",
  "   → Teal",
  " ● Which routes do you want enabled?",
  "   → Qwen",
  "",
  "Ready to submit your answers?",
  "",
  "❯ 1. Submit answers",
  "  2. Cancel",
];

describe("a multi-question dialog", () => {
  it("keeps the tab bar out of the question", () => {
    const choice = detectChoice(multi("first"));
    expect(choice?.question).toBe("Which routes do you want enabled?");
    expect(choice?.header).toBe("");
  });

  it("reads Next as a row of its own, not as the description of the row above", () => {
    const choice = detectChoice(multi("first"))!;
    expect(choice.options.map((option) => [option.label, option.description])).toEqual([
      ["Qwen", "Route requests to the Qwen model family."],
      ["Llama", "Route requests to the Llama model family."],
      ["Frontier", "Route requests to frontier Claude models."],
      ["Type something", ""],
      ["Next", ""],
      ["Chat about this", ""],
    ]);
    expect(nextRowIndex(choice)).toBe(4);
  });

  it("reads the checkboxes, so a multi-select is one", () => {
    const choice = detectChoice(multi("first", "[✔]"))!;
    expect(choice.multi).toBe(true);
    expect(choice.options.map((option) => option.checked)).toEqual([true, false, false, false, undefined, undefined]);
  });

  it("treats a checkbox Type something row as the typed one", () => {
    const choice = detectChoice(multi("first"))!;
    expect(choice.options.map((option) => option.freeText)).toEqual([false, false, false, true, false, false]);
  });

  it("still sees the menu while the cursor is on Next", () => {
    const choice = detectChoice(multi("next"))!;
    expect(choice.cursor).toBe(4);
    expect(choice.options).toHaveLength(6);
  });

  it("reads the review screen, which has no footer", () => {
    const choice = detectChoice(review)!;
    expect(choice.options.map((option) => option.label)).toEqual(["Submit answers", "Cancel"]);
    expect(choice.question).toContain("Ready to submit your answers?");
    expect(advanceIndex(choice)).toBe(0);
  });
});

describe("keysForPicks", () => {
  const frame = () => detectChoice(multi("first", "[✔]"))!;

  it("toggles only what differs, then moves on to Next", () => {
    // Qwen stays checked, Llama is added, then the cursor walks down to Next.
    expect(keysFor_(frame(), [0, 1])).toEqual(["\x1b[B", "\r", "\x1b[B\x1b[B\x1b[B", "\r"]);
  });

  it("unchecks a row the person put down", () => {
    expect(keysFor_(frame(), [])).toEqual(["\r", "\x1b[B\x1b[B\x1b[B\x1b[B", "\r"]);
  });

  it("types into the Type something row and leaves it, since Enter would uncheck it", () => {
    expect(keysFor_(frame(), [0, 3], "Mistral")).toEqual(["\x1b[B\x1b[B\x1b[B", "Mistral", "\x1b[B", "\r"]);
  });
});

function keysFor_(choice: Parameters<typeof keysForPicks>[0], picks: number[], text = ""): string[] {
  return keysForPicks(choice, picks, text);
}

describe("a narrow terminal", () => {
  // Captured from Claude Code v2.1.318 at 44 columns: the footer wraps.
  const narrow = [
    "────────────────────────────────────────────",
    "←  ☒ Accent  ☐ Routes  ☐ Name  ✔ Submit  →",
    "",
    "Which routes do you want enabled?",
    "",
    "❯ 1. [ ] Qwen",
    "         Qwen model family",
    "  2. [ ] Llama",
    "         Llama model family",
    "  3. [ ] Type something",
    "     Next",
    "────────────────────────────────────────────",
    "  4. Chat about this",
    "",
    "Enter to select · Tab/Arrow keys to navigate",
    "· Esc to cancel",
  ];

  it("reads Esc to cancel from the wrapped footer, so Cancel stays", () => {
    expect(detectChoice(narrow)?.cancellable).toBe(true);
  });
});

describe("the review screen's summary", () => {
  it("keeps each answer on its own line", () => {
    const choice = detectChoice(review)!;
    expect(choice.question).toContain("● Which accent color do you want?\n→ Teal\n● Which routes do you want enabled?\n→ Qwen");
  });
});

describe("a very narrow terminal", () => {
  // Captured from v2.1.318 at 34 columns, cursor on Submit: a four-row footer.
  const veryNarrow = [
    "──────────────────────────────────",
    "←  ☒ Accent  ☐ Routes  ✔ Submit  →",
    "",
    "Which routes do you want enabled?",
    "",
    "  1. [ ] Qwen",
    "         Routes requests to the",
    "         Qwen model family, which",
    "         is strong at multilingual",
    "         and coding tasks.",
    "  2. [ ] Type something",
    "❯    Submit",
    "──────────────────────────────────",
    "  3. Chat about this",
    "",
    "Enter to select · Tab/Arrow keys",
    "to navigate · ctrl+g to edit in VS",
    "Code · Esc to cancel",
  ];

  it("still reads Esc to cancel, and the wrapped descriptions stay with their rows", () => {
    const choice = detectChoice(veryNarrow)!;
    expect(choice.cancellable).toBe(true);
    expect(choice.cursor).toBe(2);
    expect(choice.options[0]?.description).toBe("Routes requests to the Qwen model family, which is strong at multilingual and coding tasks.");
  });
});

describe("choiceKey", () => {
  const menu = (question: string, labels = ["Purple", "Teal"]) => ({
    header: "Accent",
    question,
    options: labels.map((label) => ({ label, description: "", freeText: false })),
    cursor: 0,
    cancellable: true,
    multi: false,
  });

  it("is the same while only a counter in the dialog's text ticks", () => {
    expect(choiceKey(menu("Which accent? (continuing in 59s)"))).toBe(choiceKey(menu("Which accent? (continuing in 58s)")));
  });

  it("changes for a different question, and for different options", () => {
    expect(choiceKey(menu("Which accent?"))).not.toBe(choiceKey(menu("Which route?")));
    expect(choiceKey(menu("Which accent?"))).not.toBe(choiceKey(menu("Which accent?", ["Purple", "Gold"])));
  });

  it("ignores where the cursor is", () => {
    expect(choiceKey({ ...menu("Which accent?"), cursor: 1 })).toBe(choiceKey(menu("Which accent?")));
  });
});

// Real Claude Code 2.1.318 at 34 by 20 (COI-3259): the top of the dialog scrolls away.
const capture = (name: string): string[] => readFileSync(new URL(`../testing/fixtures/captures/claude-2.1.318-34x20-${name}.txt`, import.meta.url), "utf8").replace(/\n+$/, "").split("\n");

describe("a dialog taller than the screen", () => {
  it("reads the options it can see and counts the ones above when the highlight is off screen", () => {
    const choice = detectChoice(capture("multi-highlight-off-screen"));
    expect(choice?.cursor).toBe(-1);
    expect(choice?.hidden).toBe(2);
    expect(choice?.multi).toBe(true);
    expect(choice?.question).toBe("");
    expect(choice?.options.map((option) => [option.number, option.label])).toEqual([
      [3, "Frontier"],
      [4, "Type something"],
      [undefined, "Submit"],
      [5, "Chat about this"],
    ]);
  });

  it("keeps the highlight when it is on screen, and still counts the hidden options", () => {
    const choice = detectChoice(capture("multi-top-off-screen"));
    expect(choice?.cursor).toBe(0);
    expect(choice?.hidden).toBe(2);
    expect(choice?.question).toBe("");
  });

  it("walks from a highlight it can see, never from a guess", () => {
    const choice = detectChoice(capture("multi-top-off-screen"))!;
    expect(keysForPicks(choice, [0])).toEqual(["\r", "\x1b[B\x1b[B", "\r"]);
  });

  it("types the printed number to answer a single-select whose highlight is off screen", () => {
    const choice: Choice = { header: "", question: "", cursor: -1, cancellable: true, multi: false, hidden: 1, options: [{ label: "Black", description: "", freeText: false, number: 3 }, { label: "Gold", description: "", freeText: false, number: 4 }] };
    expect(keysFor(choice, 1)).toEqual(["4"]);
  });

  it("sends nothing for a pick it cannot place, and nothing for a multi-select with no highlight", () => {
    const choice = detectChoice(capture("multi-highlight-off-screen"))!;
    expect(keysForPicks(choice, [0])).toEqual([]);
    expect(keysFor(choice, 1)).toEqual([]);
  });

  it("is not clipped when the harness windows its own list or numbers from 1", () => {
    expect(detectChoice(["Which?", "", "❯ 1. Black", "  2. Gold", "", "Enter to select · Esc to cancel"])?.hidden).toBeUndefined();
  });

  it("reads past the rule above Chat about this when the highlight is on that row", () => {
    const choice = detectChoice(["Which?", "", "  1. Black", "  2. Gold", "──────────────", "❯ 3. Chat about this", "", "Enter to select · Esc to cancel"]);
    expect(choice?.options.map((option) => option.label)).toEqual(["Black", "Gold", "Chat about this"]);
    expect(choice?.cursor).toBe(2);
  });
});

describe("a screen that waits on Enter alone (COI-3680)", () => {
  it("reads the security notes as a card with one Continue row, so a message waits", () => {
    const found = detectChoice(securityNotes);
    expect(found).toMatchObject({ waiting: true, cancellable: false, multi: false, cursor: 0, options: [{ label: "Continue", freeText: false }] });
    expect(found?.question).toBe("Security notes:\n1. Claude can make mistakes. You're responsible for Claude's actions and should always review them, especially when running code.\n2. Due to prompt injection risks, only use it with code you trust Learn more: https://code.claude.com/docs/en/security");
  });

  it("answers with Enter alone", () => {
    expect(keysFor(detectChoice(securityNotes)!, 0)).toEqual(["\r"]);
  });

  // Not captured: the string is from the 2.1.327 binary, and no real login was run.
  it("reads the line that follows a login, with what it says kept", () => {
    const found = detectChoice(["", " Login successful. Press Enter to continue…", ""]);
    expect(found?.waiting).toBe(true);
    expect(found?.question).toBe("Login successful.");
  });

  it("keeps the whole text when a narrow terminal wraps it over many rows", () => {
    const narrow = ["Security notes:", "1. Claude can make", "mistakes.", "You're responsible for", "Claude's actions and", "should always review", "them, especially when", "running code.", "2. Due to prompt", "injection risks, only", "use it with code you", "trust", "Learn more:", "https://code.claude.com", "/docs/en/security", "Press Enter to continue…"];
    expect(detectChoice(narrow)?.question.startsWith("Security notes:\n1. Claude can make mistakes. You're responsible")).toBe(true);
  });

  it("takes three dots as the ellipsis, and no ellipsis at all", () => {
    expect(detectChoice(["Press Enter to continue..."])?.waiting).toBe(true);
    expect(detectChoice(["Press Enter to continue"])?.waiting).toBe(true);
  });

  it("is not there once the prompt is, or when the phrase is only in a reply", () => {
    const reply = ["● Run it, then press Enter to continue…", "", "╭──────────────╮", "│ >            │", "╰──────────────╯", "  ? for shortcuts"];
    expect(detectChoice(reply)).toBeNull();
    expect(detectChoice([" Press Enter to continue… to see the rest", ""])).toBeNull();
    expect(detectChoice(["Press Enter to continue…", "", "  ❯ Try \"fix lint errors\""])).toBeNull();
  });

  it("leaves the screens around it as they were: the login picker is no card, the trust prompt still is", () => {
    expect(detectChoice(loginMethod)).toBeNull();
    expect(detectChoice(trust)?.waiting).toBeUndefined();
    expect(detectChoice(trust)?.options).toHaveLength(2);
  });
});

// The card shows a Type something row as Something else (COI-3689).
describe("a captured multi-select with its free-text row and footer", () => {
  const shot = (name: string): string[] => readFileSync(new URL(`../testing/fixtures/captures/claude-2.1.318-${name}.txt`, import.meta.url), "utf8").replace(/\n+$/, "").split("\n");

  it.each(["72-03-after-enter-q2", "72-05-q2-cursor-on-next", "134-01-q2"])("reads %s as a card of checkboxes with one typed row", (name) => {
    const found = detectChoice(shot(name));
    expect(found?.multi).toBe(true);
    expect(found?.options.filter((option) => option.freeText)).toHaveLength(1);
  });
});

// Claude Code 2.1.332's AskUserQuestion with previews: a boxed preview of the highlighted
// option shares the options' rows (COI-4044).
describe("a question with previews", () => {
  const shot = (name: string): string[] => readFileSync(new URL(`../testing/fixtures/captures/claude-${name.startsWith("120-notes") ? "2.1.334" : "2.1.332"}-${name}.txt`, import.meta.url), "utf8").replace(/\n+$/, "").split("\n");

  it("reads the options off the left of the box, with the wrapped Recommended label kept", () => {
    const found = detectChoice(shot("120-preview-q"));
    expect(found).toMatchObject({ header: "Send in blip", question: "How should Send behave while a blip is in flight?", cursor: 1, cancellable: true, multi: false, notes: true });
    expect(found?.options.map((option) => option.label)).toEqual(["Hold, then send (Recommended)", "Keep refusing, quieter", "Disable Send briefly", "Chat about this"]);
    expect(found?.options.map((option) => option.description)).toEqual(["", "", "", ""]);
  });

  it("gives the highlighted option the box's text and no other option any", () => {
    const found = detectChoice(shot("120-preview-q"));
    expect(found?.options.map((option) => option.preview)).toEqual([
      undefined,
      "[ Send ]  idle\n[ Send ]  blip in flight, dimmed\n[ Send ]  click ignored, no message\n[ Send ]  idle again after blip",
      undefined,
      undefined,
    ]);
  });

  it("walks from the highlight to the pick, as the footer's arrows do", () => {
    const found = detectChoice(shot("120-preview-q"))!;
    expect(keysFor(found, 0)).toEqual(["\x1b[A", "\r"]);
    expect(keysFor(found, 3)).toEqual(["\x1b[B\x1b[B", "\r"]);
  });

  it("keeps the preview on the list's option while the focus is on Chat about this", () => {
    const found = detectChoice(shot("80-preview-chat-row"))!;
    expect(found.options.map((option) => option.label)).toEqual(["Hold, then send (Recommended)", "Keep refusing, quieter", "Disable Send briefly", "Chat about this"]);
    expect(found.cursor).toBe(3);
    expect(found.options[2]?.preview?.split("\n")).toEqual(["[ Send ]  (disabled)", "[blip: in flight ]", "  ...waiting...", "[ re-enables on finish ]", "[ no queue ]"]);
    expect(keysFor(found, 0)).toEqual(["\x1b[A\x1b[A\x1b[A", "\r"]);
  });

  // Authored after a 44 column capture, whose own rows came out shifted (COI-4046).
  it("joins wrapped labels and reads the wrapped notes line at a narrow terminal", () => {
    const narrow = [
      " ☐ Send in blip", "", "How should Send behave?", "",
      "  1. Hold, then send     ┌────────┐",
      "    (Recommended)        │ [ Send │",
      "❯ 2. Keep refusing,      │  ]     │",
      "    quieter              │ idle   │",
      "  3. Disable Send        │ [ Sent │",
      "    briefly              │  ✓ ]   │",
      "                         │ done   │",
      "                         └────────┘",
      "",
      "                         Notes: press n to",
      "                                add notes",
      "",
      "────────────────────────────────────────────",
      "  Chat about this",
      "",
      "Enter to select · ↑/↓ to navigate · n to add",
      "notes · Esc to cancel",
    ];
    const found = detectChoice(narrow);
    expect(found).toMatchObject({ header: "Send in blip", cursor: 1, notes: true, cancellable: true });
    expect(found?.options.map((option) => option.label)).toEqual(["Hold, then send (Recommended)", "Keep refusing, quieter", "Disable Send briefly", "Chat about this"]);
    expect(found?.options[1]?.preview).toBe("[ Send\n ]\nidle\n[ Sent\n ✓ ]\ndone");
  });

  // `n` turns the notes line into a text box (real 2.1.334, COI-4045).
  it("still reads the dialog while the note's text box is open, though its footer no longer offers a note", () => {
    const found = detectChoice(shot("120-notes-open"))!;
    expect(found).toMatchObject({ cursor: 0, cancellable: true, multi: false });
    expect(found.options.map((option) => option.label)).toEqual(["Hold, then send (Recommended)", "Keep refusing, quieter", "Disable Send briefly", "Chat about this"]);
    expect(found.options[0]?.preview?.split("\n")[0]).toBe("[ Send ]  idle");
    expect(found.notes).toBeUndefined();
  });

  // Real 2.1.334 (COI-4045): the note rides with the highlighted row only
  // once the highlight has moved, and answers "notes only" when it never did.
  it("types a note with the pick, nudging a pick already under the highlight so it counts", () => {
    const found = detectChoice(shot("120-preview-q"))!;
    expect(keysFor(found, 0, "", "quiet")).toEqual(["\x1b[A", "n", "quiet", "\r"]);
    expect(keysFor(found, 1, "", "quiet")).toEqual(["\x1b[B\x1b[A", "n", "quiet", "\r"]);
    expect(keysFor({ ...found, cursor: 2 }, 2, "", "quiet")).toEqual(["\x1b[B\x1b[A", "n", "quiet", "\r"]);
  });

  it("sends no note with Chat about this, with no note typed, or without the dialog's notes", () => {
    const found = detectChoice(shot("120-preview-q"))!;
    expect(keysFor(found, 3, "", "quiet")).toEqual(["\x1b[B\x1b[B", "\r"]);
    expect(keysFor(found, 0, "", "")).toEqual(["\x1b[A", "\r"]);
    expect(keysFor({ ...found, notes: undefined }, 0, "", "quiet")).toEqual(["\x1b[A", "\r"]);
    expect(takesNote(found, 3)).toBe(false);
    expect(takesNote(found, 0)).toBe(true);
  });

  it("moves the highlight onto an option for its preview and answers nothing", () => {
    const found = detectChoice(shot("120-preview-q"))!;
    expect(keysToPreview(found, 2)).toEqual(["\x1b[B"]);
    expect(keysToPreview(found, 0)).toEqual(["\x1b[A"]);
    expect(keysToPreview(found, 1)).toEqual([]);
    expect(keysToPreview({ ...found, cursor: -1 }, 2)).toEqual([]);
  });

  it("is the same card when the highlight and so the preview move", () => {
    const second = detectChoice(shot("120-preview-q"))!;
    const moved = { ...second, cursor: 2, options: second.options.map((option, at) => ({ ...option, preview: at === 2 ? "[ Send ]  (disabled)" : undefined })) };
    expect(choiceKey(moved)).toBe(choiceKey(second));
  });

  it("leaves a dialog with no box as it was, with no preview and no notes", () => {
    const found = detectChoice(["Which?", "", "❯ 1. Black", "  2. Gold", "", "Enter to select · Esc to cancel"]);
    expect(found?.notes).toBeUndefined();
    expect(found?.options.every((option) => option.preview === undefined)).toBe(true);
  });
});

describe("sameCard, a dialog taller than the screen (COI-4190)", () => {
  const card = (header: string, question: string, labels = ["Hold", "Keep"]) => ({
    header,
    question,
    options: labels.map((label) => ({ label, description: "", freeText: false })),
    cursor: 0,
    cancellable: true,
    multi: false,
  });
  const whole = card("Send in blip", "How should Send behave while a blip is in flight?");

  it("is the same card when the header scrolled off the top and back", () => {
    expect(sameCard(whole, card("", whole.question))).toBe(true);
    expect(sameCard(card("", whole.question), whole)).toBe(true);
  });

  it("is the same card when the start of the question went with the header", () => {
    expect(sameCard(whole, card("", "behave while a blip is in flight?"))).toBe(true);
  });

  it("is a new card for another header, another question or other options", () => {
    expect(sameCard(whole, card("Other", whole.question))).toBe(false);
    expect(sameCard(card("", "Which route?"), card("", whole.question))).toBe(false);
    expect(sameCard(whole, card("", "Which route?"))).toBe(false);
    expect(sameCard(whole, card("", whole.question, ["Hold", "Gold"]))).toBe(false);
  });

  it("keeps the header and the whole question the screen has lost", () => {
    const shown = { ...whole };
    followReading(shown, { ...card("", "in flight?"), cursor: 1 });
    expect([shown.header, shown.question, shown.cursor]).toEqual([whole.header, whole.question, 1]);
    followReading(shown, card("Send in blip", "How should Send behave while a blip is in flight?"));
    expect(shown.header).toBe("Send in blip");
  });

  it("reads the real 120 column capture, with its top cut off, as the same card", () => {
    const rows = readFileSync(new URL("../testing/fixtures/captures/claude-2.1.332-120-preview-q.txt", import.meta.url), "utf8").replace(/\n+$/, "").split("\n");
    const found = detectChoice(rows)!;
    const cut = detectChoice(["", ...rows.slice(rows.findIndex((row: string) => /☐/.test(row)) + 1)])!;
    expect(cut.header).toBe("");
    expect(sameCard(found, cut)).toBe(true);
  });
});

// COI-4462: 2.1.341 renamed the typed row and redrew the title and long questions.
describe("Claude Code 2.1.341 captures", () => {
  const read = (name: string) => detectChoice(readFileSync(new URL(`../testing/fixtures/captures/claude-2.1.341-${name}.txt`, import.meta.url), "utf8").split("\n"))!;

  it("reads the renamed row as one that takes typing, in either kind of dialog", () => {
    for (const name of ["77-ask-q1", "77-ask-q2-typed-row", "34-ask-q3", "80-single", "44-multi-select"]) {
      expect(read(name).options.filter((option) => option.freeText).map((option) => option.label), name).toEqual(["Type something else"]);
    }
  });

  it("types the answer before Enter, so the dialog moves on", () => {
    const choice = read("77-ask-q1");
    expect(keysFor(choice, 2, "both")).toEqual(["\x1b[B\x1b[B", "both", "\r"]);
  });

  it("keeps the tab bar and the quote bars out of the question", () => {
    expect(read("77-ask-q1").question).toBe("Which colour should the new banner use? The current one clashes with the sidebar, and the print shop needs the final value before the end of the week.");
    expect(read("34-ask-q3").question).toBe("Raise how much the airship can carry before launch?");
  });

  it("takes a single question's header off its title line", () => {
    expect(read("80-single")).toMatchObject({ header: "Store", question: "Which store?" });
  });

  it("lists the review's answers one per line", () => {
    expect(read("77-ask-review").question).toBe("Colour:  Purple\nRivers:  Fix before Friday\nCargo:   After launch");
  });

  it("leaves the review's Cancel row to the card's own Cancel, and keeps a question's", () => {
    expect(echoIndex(read("77-ask-review"))).toBe(1);
    expect(echoIndex(read("80-single"))).toBe(-1);
  });

  it("reads a barred question past eight rows", () => {
    const rows = Array.from({ length: 12 }, (_, at) => `  │ part ${String.fromCharCode(97 + at)}`);
    const choice = detectChoice(["────────────", "  Ask · Long", "", ...rows, "  ❯ 1. Yes", "    2. No", "", "  enter to select · esc to cancel"])!;
    expect(choice.header).toBe("Long");
    expect(choice.question.split(" ")).toHaveLength(24);
  });
});
