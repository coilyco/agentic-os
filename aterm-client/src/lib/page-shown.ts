// A page a seat shows: found in its transcript, named in the reply (COI-4957).
import type { ToolStep } from "./transcript";

export interface PageShown {
  /** `published` is on the pages server, `hosted` is kept by the seat's host. */
  kind: "published" | "hosted";
  id: string;
}

// The two lines `treehouse page` and its MCP tools print (aterm page.go and mcp.go).
const LINE = /^(?:published (pg_[a-z2-7]{20}), \d+ files, \d+ bytes|hosted (pg_[a-z2-7]{20}), shown to \d+ clients)/m;
const TOOL = /(?:publish|host)_page$/;
// A shell step counts only when it asked for a page, so a log it printed makes no entry.
const COMMAND = /\bpage[\s_-]+(?:publish|host)\b|\b(?:publish|host)[\s_-]+page\b/;

export function pageShown(tool: ToolStep): PageShown | null {
  const asked = TOOL.test(tool.name) || (tool.class === "shell" && COMMAND.test(tool.fullSummary ?? tool.summary));
  if (!asked) return null;
  const [, published, hosted] = tool.output?.match(LINE) ?? [];
  if (published) return { kind: "published", id: published };
  return hosted ? { kind: "hosted", id: hosted } : null;
}

// A seat wrote the title and it is typed into a terminal, so no control characters.
const cleanTitle = (title: string): string => title.replace(/[\p{Cc}\p{Cf}\s]+/gu, " ").trim().slice(0, 120);

/** Null for a shell line or a slash command, which a line in front would break. */
export function withPageRef(said: string, title: string): string | null {
  if (/^[!/]/.test(said)) return null;
  const ref = `re: ${cleanTitle(title)}`;
  return said ? `${ref}\n${said}` : ref;
}
