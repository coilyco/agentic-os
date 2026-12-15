import { describe, expect, it } from "vitest";
import { bridgedDocument } from "./page-bridge";
import { addQuote, buttonPlace, QUOTE_LIMIT, quoteBlock, selectionFrom } from "./page-quote";

const box = { left: 100, top: 200, right: 180, bottom: 216 };

describe("selectionFrom", () => {
  it("reads a selection a frame posted", () => {
    expect(selectionFrom({ treehouse: "selection", text: "  two words ", box })).toEqual({ text: "two words", box });
  });

  it("reads a cleared selection, and anything that is not one, as nothing", () => {
    expect(selectionFrom({ treehouse: "selection", text: "", box: null })).toBeNull();
    expect(selectionFrom({ treehouse: "selection", text: "   ", box })).toBeNull();
    expect(selectionFrom({ treehouse: "selection", text: "x", box: { left: 1, top: "2", right: 3, bottom: 4 } })).toBeNull();
    expect(selectionFrom({ treehouse: "selection", text: 7, box })).toBeNull();
    expect(selectionFrom({ jsonrpc: "2.0", id: 1, method: "store.list" })).toBeNull();
    expect(selectionFrom(null)).toBeNull();
    expect(selectionFrom("text")).toBeNull();
  });
});

describe("quoteBlock", () => {
  it("puts every line behind a marker and drops the blank ones", () => {
    expect(quoteBlock("first line\r\n\r\n  second line  \n")).toBe("> first line\n> second line");
  });

  it("cuts a long selection at the limit", () => {
    const cut = quoteBlock("a".repeat(QUOTE_LIMIT + 50));
    expect(cut).toBe(`> ${"a".repeat(QUOTE_LIMIT)}…`);
  });
});

describe("addQuote", () => {
  it("starts an empty draft with the quote and room to write under it", () => {
    expect(addQuote("", "the plan")).toBe("> the plan\n\n");
  });

  it("keeps what was written under the last quote and adds the next beneath it", () => {
    const first = addQuote("", "the plan");
    const answered = `${first}Agreed.`;
    expect(addQuote(answered, "the date")).toBe("> the plan\n\nAgreed.\n\n> the date\n\n");
  });

  it("leaves the draft alone when nothing is quoted", () => {
    expect(addQuote("kept", " \n ")).toBe("kept");
  });
});

describe("buttonPlace", () => {
  const size = { width: 72, height: 40 };
  const within = { width: 400, height: 700 };
  const frame = { left: 12, top: 80, right: 388, bottom: 600 };

  it("sits centred above the selection", () => {
    expect(buttonPlace(box, frame, size, within)).toEqual({ left: 12 + 140 - 36, top: 80 + 200 - 40 - 8 });
  });

  it("drops below a selection too near the top to have room above", () => {
    expect(buttonPlace({ ...box, top: 4, bottom: 20 }, { ...frame, top: 0 }, size, within).top).toBe(20 + 8);
  });

  it("stays inside a narrow reader", () => {
    expect(buttonPlace({ left: 0, top: 200, right: 4, bottom: 216 }, frame, size, { width: 320, height: 700 }).left).toBe(8);
    expect(buttonPlace({ left: 370, top: 200, right: 380, bottom: 216 }, frame, size, { width: 320, height: 700 }).left).toBe(320 - 72 - 8);
  });
});

describe("the page's own script", () => {
  const doc = bridgedDocument("<html><body>hello</body></html>", { id: "pg_mine", title: "Mine" });

  it("reports a selection up, and still names its page", () => {
    expect(doc).toContain('treehouse: "selection"');
    expect(doc).toContain('"id":"pg_mine"');
    expect(doc).not.toContain("Object.freeze(PAGE)");
  });
});
