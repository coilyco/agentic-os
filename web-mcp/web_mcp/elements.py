"""A page as a compact table of what a caller can click or fill, numbered.

An agent with a small context cannot take a page's markup or its accessibility
snapshot, which run to tens of kilobytes. The table lists each visible control
once, and a step names one as `@12` instead of guessing a selector.
"""

from __future__ import annotations

import re

# Tags each listed control with data-wm-i, so a step's `@n` selects the control the
# table showed. Controls inside another listed control are left to it.
ENUMERATE_JS = """() => {
  for (const old of document.querySelectorAll('[data-wm-i]')) old.removeAttribute('data-wm-i');
  const pick = 'a[href],button,input:not([type=hidden]),select,textarea,summary,'
    + '[role=button],[role=link],[role=tab],[role=menuitem],[role=checkbox],[role=option],'
    + '[contenteditable=true],[onclick]';
  const shown = (el) => {
    const box = el.getBoundingClientRect();
    const style = getComputedStyle(el);
    return box.width > 0 && box.height > 0 && style.visibility !== 'hidden' && style.display !== 'none';
  };
  const words = (text) => (text || '').replace(/\\s+/g, ' ').trim();
  const out = [];
  const seen = new Set();
  // The page's own content before its navigation, so a cut table loses chrome first.
  const roots = [...document.querySelectorAll('main,[role=main],article')];
  const inMain = (el) => roots.some((root) => root.contains(el));
  const all = [...document.querySelectorAll(pick)];
  for (const el of [...all.filter(inMain), ...all.filter((one) => !inMain(one))]) {
    if (out.length >= 400) break;
    if (seen.has(el) || !shown(el) || (el.parentElement && el.parentElement.closest(pick) && el.tagName !== 'INPUT')) continue;
    seen.add(el);
    const tag = el.tagName.toLowerCase();
    const type = tag === 'input' ? (el.getAttribute('type') || 'text') : '';
    const name = words(el.getAttribute('aria-label')) || words(el.innerText) || words(el.getAttribute('title'))
      || words(el.getAttribute('placeholder')) || words(el.getAttribute('alt')) || words(el.value);
    const kind = el.getAttribute('role') || (tag === 'a' ? 'link' : tag === 'input' ? type : tag);
    el.setAttribute('data-wm-i', String(out.length + 1));
    let href = '';
    if (tag === 'a') {
      try {
        const to = new URL(el.href, location.href);
        href = to.origin === location.origin ? to.pathname + to.search : to.host + to.pathname;
      } catch (e) { href = ''; }
    }
    out.push({ kind, name, href, value: tag === 'input' && type !== 'password' ? words(el.value) : '' });
  }
  return out;
}"""

NAME_CHARS = 70
HREF_CHARS = 80
# Echo's tool results are cut at 8 KiB, and the listing leaves room for page text.
TABLE_CHARS = 3_000
MAX_CHARS = 5_500

INDEX = re.compile(r"^@(\d+)$")


def selector_for(selector: str) -> str:
    """The CSS selector a step's `@n` stands for, or the selector unchanged."""
    match = INDEX.match(selector)
    return f'[data-wm-i="{match.group(1)}"]' if match else selector


def _cut(text: str, limit: int) -> str:
    return text if len(text) <= limit else text[: limit - 1] + "~"


def table(items: list[dict[str, str]], limit: int = TABLE_CHARS) -> str:
    """One line per control, `[n] kind "name" href`, until the budget is spent."""
    lines: list[str] = []
    spent = 0
    for number, item in enumerate(items, start=1):
        line = f'[{number}] {item["kind"]} "{_cut(item["name"], NAME_CHARS)}"'
        if item.get("href"):
            line += f" {_cut(item['href'], HREF_CHARS)}"
        if item.get("value"):
            line += f' = "{_cut(item["value"], NAME_CHARS)}"'
        if spent + len(line) + 1 > limit:
            lines.append(f"(+{len(items) - number + 1} more controls, @n still selects them)")
            break
        lines.append(line)
        spent += len(line) + 1
    return "\n".join(lines) or "(no visible controls)"


def reading(items: list[dict[str, str]], visible_text: str) -> str:
    """The table first, so a window cut keeps it, then what the page says."""
    body = re.sub(r"\n{3,}", "\n\n", visible_text).strip()
    return f"CONTROLS\n{table(items)}\n\nTEXT\n{body}"
