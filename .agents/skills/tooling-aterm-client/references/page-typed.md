# A typed page

`typed_page` publishes a checklist, a decision list or a form as data (COI-5572). The daemon renders it, checks every answer against what was published, saves answers as they are given, and types the seat one line on Submit. It is a [hosted page](page-store.md), so it needs a durable host. For a set of questions with options, use [`ask_page`](page-ask.md).

## The seat side

* **`typed_page`** `{title, kind, spec, page?, standing?}`, or `treehouse page typed --title <name> --kind <k> --file <json|-> [--page] [--standing]`, the file being the spec. It answers at once with the page id and URL, never waits, and marks the page waiting, which pings the owner. Passing `page` replaces that page and deletes its answers.
* **`kind: checklist`** takes `spec.groups`, each `{heading?, items}`, an item being `{id, text, inferred?}`. 120 items in all. `inferred` shows a badge. Every item has a note field.
* **`kind: form`** takes `spec.fields`, up to 60 of `{id, label, type, hint?, required?, options?}`. `type` is `text`, `longtext`, `number`, `date`, `bool` or `choice`, and only `choice` takes `options`, 1 to 50.
* **`kind: decisions`** takes `spec.items`, up to 100 of `{id, title, detail?, options?, recommended?, default?, allow_custom?}`. An option is `{id, label, description?}`, 1 to 8 of them, and omitted means `approve`, `reject` and `defer`. `spec.deadline` is an RFC3339 time in the future, and a `default` needs it.\n* **`spec.sections`** are markdown context as on a [question page](page-ask.md): `{heading?, markdown, before?}`, `before` being the group, item or field number it sits above.
* **An id** matches `^[A-Za-z0-9_-]{1,40}$` and is unique on the page. Answers are keyed by it.
* **`read_typed_page`** `{page}`, or `treehouse page answers <page>`, returns `{page, kind, state, answers, rev, receipt}`. Who may read it, linked hosts included, is as for [`read_page_store`](page-store.md#who-reads-the-answers).
  * `state` is `open` until a submit, then `submitted`. `answers` are there either way.
  * `answers` is keyed by id. A checklist item is `{checked, note}`, a decision `{option or custom, note, by}` where `by` is `person` or `default`, and a field its value alone.
  * `receipt` is `{at, delivered, to}` for the last submit.

## What is stored, and what is refused

* **Keys** are `c.<id>` for a checklist item, `d.<id>` for a decision and `f.<id>` for a field, written as each answer is given, so a half-finished page survives a reload. On open the page holds every control and Submit until it has read the saved answers back, says "Loading your saved answers", and asks again while the host is slow, so a tick never saves over an answer it was not shown. Then `submitted`.
* **`bad_value`** - an id the page does not hold, a value that does not fit its item or field, or a `submitted` while a required field is empty. A required `bool` must be ticked.
* **`bad_key`** - a key outside the page's own prefix, and `receipt`, which only the daemon writes.
* **`by: default`** is the daemon's to write. A note added to a defaulted decision keeps it, and changing the choice makes it `person`.\n* The same checks bind `write_page_store`. A `null` deletes a key and always passes.

## Submit

The daemon types the seat `[from the owner, on page "<title>"] submitted`, then `id: value` lines in page order up to the message cap. A value a seat wrote rather than the owner is marked `(filled by a seat)`. The hosting seat gets it while it lives, else a seat of the page's role, else the director, as for the [reply box](page-store.md#the-reply-box). The usual key-names notice follows. The daemon then writes `receipt`, and the page says the seat was told, or that the answers are saved for when it next looks. No answer before the submit earns a message, and the submit clears the waiting mark.

## Decisions\n\n* **As they are made.** Each 5 second window of the owner's decisions is typed as one line under the owner's stamp, `id: option` for each. A submit drops the open window, since its own line carries everything.\n* **At the deadline** the daemon writes each undecided item's `default`, then types what it applied and names the items with none, which stay open. This line is stamped `[from aterm daemon]`, never as the owner: the default is the seat's own choice and the owner said nothing. It fires once, on the wall clock, so a deadline that passed while the daemon was down fires when it returns.\n\n## Where it lives

`aterm/typed_page.go` holds the spec, the write checks and delivery, and `typed_decisions.go` the decision list. `typed_page_render.go` renders each kind in the `th-` classes of `aterm-client/src/brand/controls.css`, and `typed_page.js` is the page's one script. `aterm/typed_page_test.go` covers the daemon and keeps the rendered fixtures current. `aterm-client/src/lib/typed-page.dom.test.ts` runs those fixtures in jsdom.
