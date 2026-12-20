// A click on a link in a page's frame is posted up, and the client opens it outside
// the frame, where a sign-in page can draw (COI-5431).

/** What the page posts: `{treehouse: "open-link", url}`. */
export const OPEN_LINK = "open-link";

// Runs after the page's own handlers. The pages server's nginx carries a copy of this
// script (treehouse-servers pages/nginx), so change both.
export const LINK_SCRIPT = `(function(){if(window.__thl)return;window.__thl=1;addEventListener("click",function(e){if(e.defaultPrevented||e.button)return;var a=e.target&&e.target.closest&&e.target.closest("a[href]");if(!a)return;var u;try{u=new URL(a.getAttribute("href"),location.href)}catch(x){return}if(u.protocol!=="http:"&&u.protocol!=="https:")return;if(u.href.split("#")[0]===location.href.split("#")[0])return;if(location.protocol.indexOf("http")===0&&u.host===location.host)return;e.preventDefault();parent.postMessage({treehouse:"open-link",url:u.href},"*")})})();`;

/** The page's source with the click reporter first in `<head>`, after its policy. */
export function withLinkScript(doc: string): string {
  const meta = /<meta http-equiv="Content-Security-Policy"[^>]*>/.exec(doc);
  if (!meta) return doc;
  const at = meta.index + meta[0].length;
  return doc.slice(0, at) + `<script>${LINK_SCRIPT}</script>` + doc.slice(at);
}

/** The address a frame asked to open, or null when the message is anything else. */
export function linkFrom(data: unknown): string | null {
  if (!data || typeof data !== "object") return null;
  const message = data as { treehouse?: unknown; url?: unknown };
  if (message.treehouse !== OPEN_LINK || typeof message.url !== "string" || message.url.length > 2048) return null;
  try {
    const { protocol, href } = new URL(message.url);
    return protocol === "https:" || protocol === "http:" ? href : null;
  } catch {
    return null;
  }
}

// A page cannot prove a person pressed the link, so a burst opens one tab.
export const LINK_GAP_MS = 800;
