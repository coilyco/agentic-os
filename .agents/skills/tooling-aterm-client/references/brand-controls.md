# Brand controls

The buttons, fields and cards of the COILYCO brand (COI-5276). One stylesheet, `aterm-client/src/brand/controls.css`, reads only the tokens in `src/app.css`, so a retuned palette reaches every control. The client imports it. Every page frame gets it too.

## Delivery to pages

A page runs in a srcdoc frame with no address to link, and its policy blocks a linked sheet. `pageDocument()` in `src/lib/artifact-pages.ts` inlines one `<style data-th-brand>` right after the policy, so `bridgedDocument` and every other path carry it. The sheet is the shell-free tokens (`lib/brand-sheet.ts`) plus `controls.css`. The frame follows the client's theme at the moment it is built. A page's own rules come later in the head and win a tie. A seat's generated HTML carries class names only.

## Names

Every new class has the `th-` prefix, so a seat page's own `.card` or `.button` never collides. The older `.button` and `.icon-button` names share the same rules.

* **Button** - `th-button` plus one of `th-button--primary`, `--secondary`, `--quiet`, `--danger`. Size is `--sm` (36px, 44px on a coarse pointer) or `--lg`. `--block` fills the width, `--square` is 44 by 44. `th-button-row` lays a group out. Legacy: `.button`, `.button.primary`, `.quiet`, `.danger`, `.square`.
* **Icon button** - `th-icon-button`, legacy `.icon-button` with `.outlined`.
* **Fields** - `th-field` wraps `th-label`, one of `th-input`, `th-textarea`, `th-select`, and `th-hint`. `aria-invalid="true"` draws the error edge.
* **Choices** - `fieldset.th-options` holds `label.th-option` rows, each an `input.th-check` (radio or checkbox) and a `th-option__body` of `th-option__label` and `th-option__desc`. `th-badge--recommended` marks one.
* **Layout and type** - `th-page`, `th-stack`, `th-card` with `th-card__title` and `th-card__body`, `th-heading` (`--lg`, `--sm`), `th-lede`, `th-muted`.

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
