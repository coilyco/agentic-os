import { describe, expect, it } from "vitest";
import { pageDocument } from "./artifact-pages";

describe("pageDocument carries the th- classes (COI-5276)", () => {
  it("styles a bare fragment and keeps the policy first in the head", () => {
    const doc = pageDocument("<button class=\"th-button th-button--primary\">Go</button>");
    expect(doc).toMatch(/<head><meta http-equiv="Content-Security-Policy"[^>]*><style data-th-brand>/);
    expect(doc).toContain(".th-button--primary");
    expect(doc).toContain("--brand:");
  });
  it("carries the footer and the empty state to a page (COI-5418)", () => {
    const doc = pageDocument("<footer class=\"th-footer\">COILYCO</footer><p class=\"th-empty\">Nothing yet.</p>");
    expect(doc).toContain(".th-footer");
    expect(doc).toContain(".th-empty");
    expect(doc).not.toContain("th-button--sm");
  });
  it("leaves the shell's tokens out of the page", () => {
    const doc = pageDocument("<p>hi</p>");
    expect(doc).not.toContain("--ansi-");
    expect(doc).not.toContain("--safe-top");
  });
  it("follows the client's light theme at the moment it is built", () => {
    document.documentElement.dataset.theme = "light";
    expect(pageDocument("<html><head></head><body>x</body></html>")).toContain('<html data-theme="light">');
    document.documentElement.dataset.theme = "dark";
    expect(pageDocument("<html><head></head><body>x</body></html>")).not.toContain('data-theme="light">');
    delete document.documentElement.dataset.theme;
  });
});
