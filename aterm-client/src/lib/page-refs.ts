// A tracker ref in a seat's page (COI-6369), drawn as a link with its title and status.
// The frame finds ref-shaped words, the client keeps those the host's patterns accept.
import type { LinkResult } from "./link-refs";

/** The page posts `{treehouse: "refs", refs}`. The client answers `REFS_RESOLVED`. */
export const REFS_ASK = "refs";
export const REFS_RESOLVED = "refs-resolved";

/** Refs one frame may ask about. A page that prints more has its first ones hydrated. */
export const MAX_REFS = 100;

/** The shape a word needs to be asked about. The host's patterns decide the rest. */
export const REF_SHAPE = /^[A-Z][A-Z0-9]{1,9}-\d{1,6}$/;

// Render time, since a status moves and a public link must not carry a private title.
// nginx holds a copy (treehouse-servers pages/nginx). No quote, dollar or newline in it.
export const REFS_SCRIPT = String.raw`(function(){if(window.__thx)return;window.__thx=1;var RE=/\b[A-Z][A-Z0-9]{1,9}-\d{1,6}\b/g,got={},asked={},count=0,timer=0,SKIP={A:1,SCRIPT:1,STYLE:1,TEXTAREA:1,CODE:1,PRE:1,NOSCRIPT:1};function skipped(n){for(var p=n.nodeType===1?n:n.parentNode;p&&p.nodeType===1;p=p.parentNode){if(SKIP[p.nodeName]||p.hasAttribute("data-th-ref"))return true}return false}function each(s,fn){var re=new RegExp(RE.source,"g"),m,b,a;while((m=re.exec(s))){b=s.charAt(m.index-1);a=s.charAt(m.index+m[0].length);if(/[\/#=-]/.test(b)||/[\/-]/.test(a))continue;fn(m)}}function texts(root){var out=[],w,t;if(!root||skipped(root))return out;if(root.nodeType===3){out.push(root);return out}if(root.nodeType!==1)return out;w=document.createTreeWalker(root,4);while((t=w.nextNode())){if(!skipped(t))out.push(t)}return out}function ask(nodes){var refs=[];nodes.forEach(function(t){each(t.nodeValue,function(m){if(!asked[m[0]]&&count<100){asked[m[0]]=1;count++;refs.push(m[0])}})});if(refs.length)parent.postMessage({treehouse:"refs",refs:refs},"*")}function wrap(t){var s=t.nodeValue,last=0,f=null;each(s,function(m){var g=got[m[0]],a,c;if(!g)return;f=f||document.createDocumentFragment();f.appendChild(document.createTextNode(s.slice(last,m.index)));a=document.createElement("a");a.setAttribute("href",g.url);a.setAttribute("data-th-ref","");a.textContent=m[0];f.appendChild(a);c=document.createElement("span");c.setAttribute("data-th-ref","");c.style.opacity="0.8";c.textContent=" "+g.title+(g.status?" ("+g.status+")":"");f.appendChild(c);last=m.index+m[0].length});if(f){f.appendChild(document.createTextNode(s.slice(last)));if(t.parentNode)t.parentNode.replaceChild(f,t)}}function sweep(root){var nodes=texts(root);ask(nodes);nodes.forEach(wrap)}var added=[];function later(n){added.push(n);if(timer)return;timer=setTimeout(function(){var list=added;added=[];timer=0;list.forEach(function(x){if(x.isConnected)sweep(x)})},150)}function start(){if(!document.body)return;sweep(document.body);new MutationObserver(function(rs){rs.forEach(function(r){if(r.type==="characterData")later(r.target);else r.addedNodes.forEach(later)})}).observe(document.body,{subtree:true,childList:true,characterData:true})}addEventListener("message",function(e){var d=e.data;if(e.source!==parent||!d||d.treehouse!=="refs-resolved"||!Array.isArray(d.links))return;d.links.forEach(function(l){if(l&&typeof l.ref==="string"&&typeof l.url==="string"&&typeof l.title==="string"&&l.url.indexOf("https://")===0)got[l.ref]={url:l.url,title:l.title,status:typeof l.status==="string"?l.status:""}});sweep(document.body)});if(document.readyState==="loading")addEventListener("DOMContentLoaded",start);else start()})();`;

/** The page's source with the ref hydrator first in `<head>`, after its policy. */
export function withRefsScript(doc: string): string {
  const meta = /<meta http-equiv="Content-Security-Policy"[^>]*>/.exec(doc);
  if (!meta) return doc;
  const at = meta.index + meta[0].length;
  return doc.slice(0, at) + `<script>${REFS_SCRIPT}</script>` + doc.slice(at);
}

/** The words a frame asked about, or null for any other message. A page can post
 *  anything, so only a ref's shape passes. */
export function refsFrom(data: unknown): string[] | null {
  if (!data || typeof data !== "object") return null;
  const message = data as { treehouse?: unknown; refs?: unknown };
  if (message.treehouse !== REFS_ASK || !Array.isArray(message.refs)) return null;
  const refs = [...new Set(message.refs.filter((ref): ref is string => typeof ref === "string" && REF_SHAPE.test(ref)))].slice(0, MAX_REFS);
  return refs.length ? refs : null;
}

/** What goes back to the frame: each answered ref, with an `https` address. */
export function refsReply(links: readonly LinkResult[]): { treehouse: string; links: { ref: string; url: string; title: string; status?: string }[] } {
  const answered = links.flatMap((link) => (link.state === "ok" && link.title && link.url?.startsWith("https://") ? [{ ref: link.ref, url: link.url, title: link.title, ...(link.status ? { status: link.status.name } : {}) }] : []));
  return { treehouse: REFS_RESOLVED, links: answered };
}
