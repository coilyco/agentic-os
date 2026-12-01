# /// script
# requires-python = ">=3.12"
# ///
"""Build the review gallery page from what `just aterm-client-review` shot.

Reads testbed/review/out/gallery/{states.json,shots/,meta/} and writes index.html
beside them, ready to publish as one Artifact with the shots as its files.
Walkthrough: the aterm-client skill's review-pass reference.
"""
import argparse
import html
import json
from datetime import date
from pathlib import Path

CLIENT = Path(__file__).resolve().parent.parent
GALLERY = CLIENT / "testbed" / "review" / "out" / "gallery"
WIDTHS = [390, 820, 1440]
WIDTH_NAMES = {390: "phone", 820: "tablet", 1440: "desktop"}
HEIGHTS = {390: 844, 820: 1180, 1440: 900}

PAGE = Path(__file__).with_name("review_gallery.html").read_text()


def esc(text: str) -> str:
    return html.escape(text, quote=True)


def figure(state: dict, width: int, meta: dict | None) -> str:
    anchor = f"{state['id']}-{width}"
    label = f"{esc(state['name'])} // {WIDTH_NAMES[width]} {width}"
    ratio = f"{width} / {HEIGHTS[width]}"
    if not meta or not meta.get("ok"):
        why = esc((meta or {}).get("note") or "not shot on this run")
        return (
            f'<figure class="shot missing" id="{anchor}" style="--ratio:{ratio}">'
            f'<div class="frame"><p>No shot. {why}</p></div>'
            f"<figcaption>{label}</figcaption></figure>"
        )
    src = f"shots/{anchor}.jpg"
    note = f'<span class="note">{esc(meta["note"])}</span>' if meta.get("note") else ""
    edges = meta.get("edges")
    if edges:
        # A raw measurement under the page gutter (16px) is marked, never judged.
        def gap(side: str) -> str:
            px, what = edges[side], edges[f"{side}What"]
            if px < 0:
                return f'<span class="gap">{side} scrolls</span>'
            tight = " tight" if px < 16 else ""
            return f'<span class="gap{tight}" title="{esc(what)}">{side} {px}px</span>'

        note += f'<span class="edges">{gap("top")} {gap("bottom")}</span>'
    return (
        f'<figure class="shot" id="{anchor}" style="--ratio:{ratio}">'
        f'<button class="frame" type="button" data-full="{src}" aria-label="Open {label} full size">'
        f'<img src="{src}" alt="{label}" loading="lazy" decoding="async" width="{width}" height="{HEIGHTS[width]}"></button>'
        f"<figcaption>{label}{note}</figcaption></figure>"
    )


def build(version: str, commit: str) -> Path:
    states = json.loads((GALLERY / "states.json").read_text())
    metas: dict[str, dict] = {}
    for path in (GALLERY / "meta").glob("*.json"):
        metas[path.stem] = json.loads(path.read_text())
    groups: dict[str, list[dict]] = {}
    for state in states["shot"]:
        groups.setdefault(state["group"], []).append(state)

    index, sections = [], []
    shot_count = 0
    for group, members in groups.items():
        slug = members[0]["group_id"]
        items = "".join(f'<li><a href="#{s["id"]}">{esc(s["name"])}</a></li>' for s in members)
        index.append(f'<li><a class="group-link" href="#{slug}">{esc(group)}</a><ul>{items}</ul></li>')
        rows = []
        for state in members:
            figures = []
            for width in WIDTHS:
                meta = metas.get(f"{state['id']}-{width}")
                shot_count += bool(meta and meta.get("ok"))
                figures.append(figure(state, width, meta))
            rows.append(
                f'<article class="state" id="{state["id"]}">'
                f'<header><h3>{esc(state["name"])}</h3><p class="how">{esc(state["how"])}</p>'
                f'<code>{esc(state["id"])}</code></header>'
                f'<div class="strip" tabindex="0" role="group" aria-label="{esc(state["name"])} at three widths">{"".join(figures)}</div></article>'
            )
        sections.append(f'<section class="group" id="{slug}"><h2>{esc(group)}</h2>{"".join(rows)}</section>')

    skipped = "".join(
        f'<li><strong>{esc(s["name"])}</strong> - {esc(s["why"])}</li>' for s in states["skipped"]
    )
    body = (
        PAGE.replace("{{VERSION}}", esc(version))
        .replace("{{COMMIT}}", esc(commit))
        .replace("{{DATE}}", date.today().isoformat())
        .replace("{{STATE_COUNT}}", str(len(states["shot"])))
        .replace("{{SHOT_COUNT}}", str(shot_count))
        .replace("{{SKIP_COUNT}}", str(len(states["skipped"])))
        .replace("{{INDEX}}", "".join(index))
        .replace("{{SKIPPED}}", skipped)
        .replace("{{SECTIONS}}", "".join(sections))
    )
    out = GALLERY / "index.html"
    out.write_text(body)
    return out


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True, help="the release shot, e.g. aos-v0.733.0")
    parser.add_argument("--commit", default="", help="the commit that release builds from")
    args = parser.parse_args()
    print(build(args.version, args.commit))


if __name__ == "__main__":
    main()
