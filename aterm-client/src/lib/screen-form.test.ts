import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { readScreenForm } from "./screen-form";

const capture = (name: string): string[] => readFileSync(`${import.meta.dirname}/../testing/fixtures/forms/${name}.txt`, "utf8").replace(/\n+$/, "").split("\n");

describe("readScreenForm", () => {
  const rows = capture("mcp-consent-51");

  it("reads an MCP server's form as its title and the rows under it", () => {
    const form = readScreenForm("choice", rows)!;
    expect(form.title).toBe("MCP server “example_mcp” requests your input");
    expect(form.rows.join("\n")).toContain("Consent:");
    expect(form.rows.join("\n")).toContain("❯ Accept    Decline");
    expect(form.rows.join("\n"), "the footer is not a row").not.toContain("esc to cancel");
    expect(form.rows.join("\n"), "what the seat printed above the form stays out").not.toContain("Running");
  });

  it("offers sideways keys for a row of buttons and not for a plain list", () => {
    expect(readScreenForm("choice", rows)!.sideways).toBe(true);
    const list = ["──────────────────", "  Pick one", "", "  ❯ First", "    Second", "", "  Enter to select · Esc to cancel"];
    expect(readScreenForm("choice", list)!.sideways).toBe(false);
  });

  it("reads nothing from a seat at rest or working, or from a screen with no footer", () => {
    expect(readScreenForm("idle", rows)).toBeNull();
    expect(readScreenForm("busy", rows)).toBeNull();
    expect(readScreenForm("choice", rows.slice(0, 6))).toBeNull();
  });

  it("knows Tab when the footer names it", () => {
    const tabbed = ["──────────────────", "  Form", "  ❯ A    B", "", "  Tab to switch · Esc to cancel"];
    expect(readScreenForm("unknown", tabbed)!.tab).toBe(true);
  });
});
