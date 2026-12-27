# Asking the human

Extracted from the always-loaded base. The rule there is to ask with a structured question tool and to escalate past a gate without blocking. The mechanics:

* **Question tool** - Treehouse `ask_choice`, or `send_user_question` from a worker seat. Up to four questions per call, recommended option first. Past four, ask the four that unblock the most and repeat.
* **A note** - something dangerous happening, or a short ask, goes in `send_note`, which stays under Kai's text entry and rings her phone until she dismisses it.
* **A page** - anything longer or significant goes on a Treehouse page (`publish_page` or `host_page`).
* **A gate's stated default** runs at its deadline, without asking again. Escalating past a gate to Kai never blocks the seat: it is a page or a notify, never a question card, because a card takes no input and every message behind it waits.
* **Deferring a decision** is only free while the cost of being wrong stays flat or falls. A fixed external date, an underlying dependency going away, or a decaying mental index all raise it, so check it now.
* **Deadlines** - a peer message a gate or deadline depends on is sent `urgent` or with its `deadline`, which alerts Kai if the recipient is at a card.
* **Crunch window** - in a declared window (demo prep, incident, deadline) the tooling surface is frozen. A new repository, server process or HTTP route goes to the human as an escalation with a one-line justification, never self-served and never asked in passing. A refused repository creation there is the system working, so the way forward is escalation and no permission grant. Existing surfaces grow through a guardfile grant or a skill, which stay inside review.
* **A brief that names infrastructure** opens with one provenance line per named component, whether it exists, is owned by another lane, or is to be built. The default line is "Infrastructure named here exists or is owned elsewhere, you consume it and build none", because a described surface with no provenance reads as a spec and an agent in goal mode builds it.
