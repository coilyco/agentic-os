// A view's document and its content policy, kept apart from the MCP libraries so the
// pages list can build one without loading them (COI-4030).

export interface ViewCsp {
  connectDomains?: string[];
  resourceDomains?: string[];
  frameDomains?: string[];
  baseUriDomains?: string[];
}

const sources = (domains: string[] | undefined): string => (domains?.length ? ` ${domains.join(" ")}` : "");

/** The spec's policy from `_meta.ui.csp`: nothing leaves the view undeclared. */
export function cspFor(csp: ViewCsp = {}): string {
  return [
    "default-src 'none'",
    `script-src 'unsafe-inline'${sources(csp.resourceDomains)}`,
    `style-src 'unsafe-inline'${sources(csp.resourceDomains)}`,
    `img-src data: blob:${sources(csp.resourceDomains)}`,
    `font-src data:${sources(csp.resourceDomains)}`,
    `media-src data: blob:${sources(csp.resourceDomains)}`,
    `connect-src${sources(csp.connectDomains) || " 'none'"}`,
    `frame-src${sources(csp.frameDomains) || " 'none'"}`,
    `base-uri${sources(csp.baseUriDomains) || " 'none'"}`,
    "object-src 'none'",
    "form-action 'none'",
  ].join("; ");
}

const escapeAttribute = (text: string): string => text.replace(/&/g, "&amp;").replace(/"/g, "&quot;");

/** The view's HTML with its policy pinned first in <head>, ahead of anything it loads. */
export function viewDocument(html: string, csp?: ViewCsp): string {
  const meta = `<meta http-equiv="Content-Security-Policy" content="${escapeAttribute(cspFor(csp))}">`;
  const head = /<head[^>]*>/i.exec(html);
  if (head) return html.slice(0, head.index + head[0].length) + meta + html.slice(head.index + head[0].length);
  const root = /<html[^>]*>/i.exec(html);
  if (root) return html.slice(0, root.index + root[0].length) + `<head>${meta}</head>` + html.slice(root.index + root[0].length);
  return `<!doctype html><html><head>${meta}</head><body>${html}</body></html>`;
}
