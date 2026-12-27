# Brand controls

The buttons, fields and cards of the COILYCO brand (COI-5276). One stylesheet, `aterm-client/src/brand/controls.css`, reads only the tokens in `src/app.css`, so a retuned palette reaches every control. The client imports it. Every page frame gets it too.

## Delivery to pages

A page runs in a srcdoc frame with no address to link, and its policy blocks a linked sheet. `pageDocument()` in `src/lib/artifact-pages.ts` inlines one `<style data-th-brand>` right after the policy, so `bridgedDocument` and every other path carry it. The sheet is the shell-free tokens (`lib/brand-sheet.ts`) plus `controls.css`. The frame follows the client's theme at the moment it is built. A page's own rules come later in the head and win a tie. A seat's generated HTML carries class names only.

## Names

Every new class has the `th-` prefix, so a seat page's own `.card` or `.button` never collides. The older `.button` and `.icon-button` names share the same rules.

* **Button** - `th-button` plus one of `th-button--primary`, `--secondary`, `--quiet`, `--danger`. There is one size, 44px, so no `--sm` or `--lg` (COI-5418). `--block` fills the width, `--square` is 44 by 44. `th-button-row` lays a group out. Legacy: `.button`, `.button.primary`, `.quiet`, `.danger`, `.square`.
* **Icon button** - `th-icon-button`, legacy `.icon-button` with `.outlined`.
* **Fields** - `th-field` wraps `th-label`, one of `th-input`, `th-textarea`, `th-select`, and `th-hint`. `aria-invalid="true"` draws the error edge.
* **Choices** - `fieldset.th-options` holds `label.th-option` rows, each an `input.th-check` (radio or checkbox) and a `th-option__body` of `th-option__label` and `th-option__desc`. `th-badge--recommended` marks one.
* **Layout and type** - `th-page`, `th-stack`, `th-card` with `th-card__title` and `th-card__body`, `th-heading` (`--lg`, `--sm`), `th-lede`, `th-muted`.
* **Empty and footer** - `th-empty` with `th-empty__title` and `th-empty__body` is the one empty and loading state. `th-footer` is the page footer, with the metrics of the sites' shared k-footer.

## One version of each control (COI-5418)

The sheet is the baseline for the client, the pages, and the other COILYCO surfaces. A component takes its metrics from a class here and keeps only layout in its own style block. Colors stay as each surface has them.

* **Button** - 44px high, padding 0 18px, radius 10px, 600 15px/1.2. Primary adds an inset highlight, secondary has none.
* **Field** (input, select, textarea) - 44px high, padding 10px 12px, radius 10px, 1px field edge, 400 16px/1.4 in the body font. Textarea is 96px high.
* **Card and tile** - radius 12px, padding 16px, gap 12px, 1px border, no shadow, title 600 18px/1.25 in the display font.
* **Heading** - 700 28px/1.15 with 0.01em tracking. `--lg` is 36px and `--sm` is 600 18px.
* **Option row** - radius 10px, padding 12px 14px, 44px high, 22px check, brand edge and a 12% brand fill when picked.
* **Empty and loading** - centered, padding 24px 16px, 1px dashed edge, radius 12px, title 600 18px, body 400 14px.
* **Footer** - padding 32px 24px, 2px brand top edge, 18px text.

`src/lib/brand-kit-sources.test.ts` fails when a component sets its own radius, type, padding or height on a plain button, field or textarea. A new second variant goes in the sheet or nowhere.

## Rules

* **One primary per group.** Primer says never more than one in a group and rarely more than one per page. Roles, Settings and Back are secondary for this reason.
* **A busy button sets `aria-busy="true"`, never `disabled`.** It keeps its size and its focus, and the label gives way to a spinner. The handler must ignore a click while busy, since CSS cannot. Primer uses `aria-disabled` plus a polite live region, and Radix's `loading` keeps the size.
* **Disabled and `aria-disabled` read as inactive** with no opacity, so the label still reads at 4.5:1.
* **Hover, active and focus-visible** are in the sheet. Focus is a 2px brand outline offset 2px. Hover is gated on `(hover: hover)`.

## Checked

`src/lib/brand-controls.test.ts` reads every `--btn-bg` with its `--btn-fg` from `controls.css`, resolves them through `app.css` for the dark and the light theme, and needs 4.5:1 for the rest, hover, active and disabled states. A field edge and the focus ring need 3:1. Touch targets read at 44px. `src/lib/brand-sheet.test.ts` and `src/lib/brand-page.dom.test.ts` cover the sheet and the page injection. No test restates a colour.

A still frame cannot hold a pointer, so to look at a state, force it with the browser's own devtools pseudo-state toggles on a page that uses the classes.

## Outside conventions

Read on their own pages on 2026-12-15. Matched: variant and size as separate axes, one primary per group, loading keeps size and focus. Not matched: their look.

* GitHub Primer, [Button](https://primer.style/product/components/button/) and its [accessibility page](https://primer.style/product/components/button/accessibility/).
* Radix Themes, [Button](https://www.radix-ui.com/themes/docs/components/button).
