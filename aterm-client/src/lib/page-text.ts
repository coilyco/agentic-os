// What a page says, for reading aloud: its words in order, with scripts, styles and
// hidden parts left out and a paragraph break wherever a block ends (COI-6398).
const SKIP = new Set(["SCRIPT", "STYLE", "NOSCRIPT", "TEMPLATE", "SVG", "IFRAME", "CANVAS", "HEAD", "TITLE"]);
const BLOCK = new Set(["P", "DIV", "SECTION", "ARTICLE", "HEADER", "FOOTER", "MAIN", "ASIDE", "NAV", "UL", "OL", "LI", "H1", "H2", "H3", "H4", "H5", "H6", "TABLE", "TR", "BLOCKQUOTE", "PRE", "FIGURE", "FIGCAPTION", "DETAILS", "SUMMARY", "DL", "DT", "DD", "HR", "FORM", "FIELDSET"]);

export function pageText(html: string): string {
  const body = new DOMParser().parseFromString(html, "text/html").body;
  const out: string[] = [];
  const walk = (node: Node): void => {
    if (node.nodeType === Node.TEXT_NODE) {
      out.push(node.textContent ?? "");
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    const el = node as Element;
    if (SKIP.has(el.tagName.toUpperCase()) || el.hasAttribute("hidden") || el.getAttribute("aria-hidden") === "true") return;
    if (el.tagName === "BR") return void out.push("\n");
    const block = BLOCK.has(el.tagName.toUpperCase());
    if (block) out.push("\n\n");
    for (const child of el.childNodes) walk(child);
    if (block) out.push("\n\n");
  };
  walk(body);
  return out
    .join("")
    .replace(/[ \t\f\v\u00a0]+/g, " ")
    .replace(/ ?\n ?/g, "\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

/** Pieces of at most `cap` characters, cut at paragraph then sentence ends, so each can
 * be sent as one request and a pause between them lands where a person would breathe. */
export function chunkText(text: string, cap: number): string[] {
  const pieces: string[] = [];
  let current = "";
  let gap = " ";
  const flush = (): void => {
    if (current.trim()) pieces.push(current.trim());
    current = "";
  };
  for (const paragraph of text.split(/\n{2,}/)) {
    for (const sentence of paragraph.split(/(?<=[.!?])\s+/)) {
      for (const part of wrap(sentence, cap)) {
        if (current && current.length + gap.length + part.length > cap) flush();
        current += (current ? gap : "") + part;
        gap = " ";
      }
    }
    gap = "\n\n";
  }
  flush();
  return pieces;
}

function wrap(sentence: string, cap: number): string[] {
  if (sentence.length <= cap) return [sentence];
  const parts: string[] = [];
  let rest = sentence;
  while (rest.length > cap) {
    const at = rest.lastIndexOf(" ", cap);
    const cut = at > 0 ? at : cap;
    parts.push(rest.slice(0, cut));
    rest = rest.slice(cut).trimStart();
  }
  if (rest) parts.push(rest);
  return parts;
}
