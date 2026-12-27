# A question page

`ask_page` puts a set of questions in front of the owner on one page the daemon renders (COI-5275). It is [`ask_choice`](choices.md) for a longer ask: the same question schema, with more questions and context text. The page is a [hosted page](page-store.md), so it needs a durable host and answers land in the page store.

## The seat side

* **`ask_page`** `{title, questions, sections?, page?, standing?}`, or `treehouse page ask --title <name> --form <file|-> [--page] [--standing]`, the file being the same JSON as `{questions, sections}`. It answers at once with the page id and URL, never waits, and marks the page waiting, which pings the owner. Cite the page by that full URL.
* **`questions`** are `ask_choice` questions: `question`, `header`, `options` (`label`, `description`, `recommended`), `multiSelect`, `allow_other` (typing is on unless false). 1 to 32 of them. Options are 2 to 4 each, or none with `allow_other` for a free-text question. An option's `preview` is not drawn on a page.
* **`sections`** are markdown context: `{heading?, markdown, before?}`. `before` is the question number a section sits above, and 0 or absent puts it at the top. The renderer takes paragraphs, `###` headings, lists, fenced code, bold, code and links. A link shows as its text and address, since the frame is sandboxed. Raw HTML is shown as text.
* **The daemon renders it.** The seat writes no HTML or CSS (`aterm/question_page.go`). The markup carries only the `th-` classes of the client's brand sheet (`aterm-client/src/brand/controls.css`), which the client injects into every page, so a restyle is one edit there. The recommended option is listed first, and a COILYCO line sits above the title.

## What the owner's answers look like

* **One key a question**, `q1` to `qN` in the order asked. The value is `{question, picks, labels, text}`. `picks` are indexes into the options as the seat wrote them, from 0, whatever order the page showed. `text` is the typed answer. A single-select question holds a pick or text, and a multi-select holds both.
* **`submitted`** `{answered: N}` is written last. The page writes at most 10 keys a second, so it paces them and waits out a `rate_limited`.
* **The notice.** The seat gets one `read_messages` line, `page <id> "<title>": q1, q2, ..., submitted changed, rev <n>`, only when `submitted` is written. Answers before it earn none, so a half-answered page is silent. Read them with `read_page_store`, by the role that asked and prod-director.
* **The page stops waiting** when `submitted` is written, which clears the waiting mark clients show.
* **A reload shows the earlier answers** from the store, and submitting again overwrites them.

## Replacing one

Passing `page` swaps the form in place. Every answer is deleted, as a tombstone a client reading `since_rev` sees, because an answer to the old question 1 is not one to the new. The owner's `treehouse.reply.` keys stay.

## Refusals

* `not_durable` on a host that keeps no pages, as for `host_page`.
* A form that fails the limits above is refused with the reason in words, from the seat's own call before the daemon and again from the daemon.
* `secret_in_page` if the rendered page holds a live session token.

## Where it is tested

`aterm/question_page_test.go` covers validation, escaping, the order of options and sections, the hosted frame, the submit notice and the replace.
