// The script a page frame carries (COI-5514): utc-times.js itself, run in the page.
import source from "./utc-times.js?raw";

// A page has no message time, so a bare time takes the day the page last changed.
export const UTC_SCRIPT = `(function(){if(window.__thu)return;window.__thu=1;\n${source.replace(/^export /gm, "")}\naddEventListener("DOMContentLoaded",function(){watchUtc(document,Date.parse(document.lastModified)||Date.now())})})();`;

/** The page's source with the converter first in `<head>`, after its policy. */
export function withUtcScript(doc: string): string {
  const meta = /<meta http-equiv="Content-Security-Policy"[^>]*>/.exec(doc);
  if (!meta) return doc;
  const at = meta.index + meta[0].length;
  return doc.slice(0, at) + `<script>${UTC_SCRIPT}</script>` + doc.slice(at);
}
