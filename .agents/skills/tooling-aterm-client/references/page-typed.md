# A typed page

`typed_page` publishes a checklist or a form as data (COI-5572). The daemon renders it, checks every answer against what was published, saves answers as they are given, and types the seat one line on Submit. It is a [hosted page](page-store.md), so it needs a durable host. For a set of questions with options, use [`ask_page`](page-ask.md).

## The seat side

* **`typed_page`** `{title, kind, spec, page?, standing?}`, or `treehouse page typed --title <name> --kind <k> --file <json|-> [--page] [--standing]`, the file being the spec. It answers at once with the page id and URL, never waits, and marks the page waiting, which pings the owner. Passing `page` replaces that page and deletes its answers.
* **`kind: checklist`** takes `spec.groups`, each `{heading?, items}`, an item being `{id, text, inferred?}`. 120 items in all. `inferred` shows a badge. Every item has a note field.
* **`kind: form`** takes `spec.fields`, up to 60 of `{id, label, type, hint?, required?, options?}`. `type` is `text`, `longtext`, `number`, `date`, `bool` or `choice`, and only `choice` takes `options`, 1 to 50.
* **`spec.sections`** are markdown context as on a [question page](page-ask.md): `{heading?, markdown, before?}`, `before` being the group or field number it sits above.
* **An id** matches `^[A-Za-z0-9_-]{1,40}$` and is unique on the page. Answers are keyed by it.
* **`read_typed_page`** `{page}`, or `treehouse page answers <page>`, returns `{page, kind, state, answers, rev, receipt}`. Who may read it, linked hosts included, is as for [`read_page_store`](page-store.md#who-reads-the-answers).
  * `state` is `open` until a submit, then `submitted`. `answers` are there either way.
  * `answers` is keyed by id. A checklist item is `{checked, note}`, and a field is its value alone.
  * `receipt` is `{at, delivered, to}` for the last submit.

## What is stored, and what is refused

* **Keys** are `c.<id>` for an item and `f.<id>` for a field, written as each answer is given, so a half-finished page survives a reload. Then `submitted`.
* **`bad_value`** - an id the page does not hold, a value that does not fit its item or field, or a `submitted` while a required field is empty. A required `bool` must be ticked.
* **`bad_key`** - a key outside the page's own prefix, and `receipt`, which only the daemon writes.
* The same checks bind `write_page_store`. A `null` deletes a key and always passes.

## Submit

The daemon types the seat `[from the owner, on page "<title>"] submitted`, then `id: value` lines in page order up to the message cap. A value a seat wrote rather than the owner is marked `(filled by a seat)`. The hosting seat gets it while it lives, else a seat of the page's role, else the director, as for the [reply box](page-store.md#the-reply-box). The usual key-names notice follows. The daemon then writes `receipt`, and the page says the seat was told, or that the answers are saved for when it next looks. No answer before the submit earns a message, and the submit clears the waiting mark.

## Where it lives

`aterm/typed_page.go` holds the spec, the write checks and delivery. `typed_page_render.go` renders each kind in the `th-` classes of `aterm-client/src/brand/controls.css`, and `typed_page.js` is the page's one script. `aterm/typed_page_test.go` covers the daemon and keeps the rendered fixtures current. `aterm-client/src/lib/typed-page.dom.test.ts` runs those fixtures in jsdom.
