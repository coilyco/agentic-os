// A form runs its own submit handler but never sends (form-action 'none'). One left to
// the browser does nothing, so the frame says so and the reader tells the person.

export const FORM_BLOCKED = "form-blocked";

// On window, so a page's own handler runs first. A submit nobody took is cancelled, or
// the frame reloads. A dialog's form only closes it, and submit() fires no event.
export const FORM_SCRIPT = `(function(){var say=function(){parent.postMessage({treehouse:"${FORM_BLOCKED}"},"*")},closes=function(f,by){return((by&&by.getAttribute("formmethod"))||f.getAttribute("method")||"").toLowerCase()==="dialog"};addEventListener("submit",function(e){if(e.defaultPrevented||closes(e.target,e.submitter))return;e.preventDefault();say()});var send=HTMLFormElement.prototype.submit;HTMLFormElement.prototype.submit=function(){if(closes(this))send.call(this);else say()}})();`;

/** The page's source with the form reporter first in `<head>`, after its policy. */
export function withFormScript(doc: string): string {
  const meta = /<meta http-equiv="Content-Security-Policy"[^>]*>/.exec(doc);
  if (!meta) return doc;
  const at = meta.index + meta[0].length;
  return doc.slice(0, at) + `<script>${FORM_SCRIPT}</script>` + doc.slice(at);
}

export const formBlocked = (data: unknown): boolean => !!data && typeof data === "object" && (data as { treehouse?: unknown }).treehouse === FORM_BLOCKED;
