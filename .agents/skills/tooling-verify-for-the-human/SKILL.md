---
name: tooling-verify-for-the-human
description: Before telling a human their ask is done, split their literal words into every item they named and reproduce their own observation per item. Triggers - verify for the human, ask is done, both, all, every, plush, acceptance check, reply done, probe, baseline, failing tests, reported clean, single reading, dated observation, still, currently, derived view, omits, complete with respect to what.
---

# Verify against the requester's words

A green check proves what it tested. When the check was written in a seat's
terms (a folder name, a label, a record's acceptance line), it proves the
seat's restatement of the ask and says nothing about the ask. COI-2683 is the
case: Kai asked for both Alpacacorn packs and every check passed with one.

**Applies to** any seat or the director, at the moment of telling a human
their ask is done, fixed, live, or listed.

## The rule

1. **Quote the ask verbatim**, then split it into every item it names. Each
   pack, page, surface, count, and search word is an item.
2. **A plural, "both", "all", "every", a number, or a nickname is an item set,
   not one item.** Resolve its size against the outside source (the author's
   mod.io listing, the vendor page, the upstream registry), never against the
   repo's own docs or the seat's own tracker. The docs are what was wrong.
3. **Reproduce the human's own observation per item.** The same search term,
   the same page, the same surface they would use. A relayed claim from another
   seat is not a reproduction. Mark it `relayed` and it fails the line.
4. **Report one line per item**, then one count line:

   ```
   <item> | <exact check> | <raw output, pasted>
   named <N>, resolved <N> against <outside source>
   ```

5. **A line that fails, returns zero, or was not run means not done.** Report
   the failing line as it is. Never drop it, and never reword the item until
   it passes.

## Replay of the COI-2683 case

State before eco-ops PR 158 (`900ec44`), ask: "both Alpacacorn packs on the
cycle 15 server and on the website", search word "plush". Raw outputs are as
recorded on COI-2683, since that change has fixed the state.

* `both packs` - author's mod.io listing, count Alpacacorn item packs - 2 (pack 2 is mod.io 5091180)
* `pack 1 on server` - list the server Mods dir for `AlpacacornItemPack` - present
* `pack 2 on server` - list the server Mods dir for `AlpacacornItemPackClothDecorations` - **no such folder, FAILS**
* `"plush" on /mods` - search /mods for `plush` - **0 hits, FAILS** (the summary read "Decorative and practical furniture and items")
* count line: named 2 packs, resolved 2 against mod.io, 1 on server

COI-2672's acceptance, "`get_mods` lists `AlpacacornItemPack`", passes this
state. Under the rule it is the `pack 1 on server` line only, and the two
failing lines above stop the report.

## A probe counts once it has failed

A probe is the command, query, or test a seat runs to show a defect is fixed
(COI-939: three seats verified three different claims through a probe that
could not observe the defect). Before its pass is evidence, run it on the
unfixed state and paste the failing output beside the passing one.

1. **Run the probe on the unfixed state first.** Check out the parent commit,
   revert the fix, or point it at the surface still holding the defect.
2. **The probe fails there, and the failure names the defect.** The output
   carries the symptom the human reported, such as the missing folder, the
   zero-hit search, or the wrong value.
3. **Report the pair.** One line holds the probe, its output on the unfixed
   state, and its output on the fixed state. A probe that passes on both states
   observes neither, so write a sharper one and report that.
4. **A state that cannot be reproduced** (the defect lived in a live system
   since repaired) is named as such, and the claim is marked `unproven`.
5. **Before trusting an empty search, run it once against a string you know is
   present,** since `-E` with `\b`, an escaped pipe, or a wrong path all
   return nothing silently (COI-1178).

## A clean report names its baseline

A change is reported clean against the failing-test set measured at HEAD
before the change (COI-1142). A suite that was already red hides a regression
inside the noise, and a suite that was green once does not say what it is now.

1. **Measure first.** Run the suite at the base commit before the first edit,
   and keep the list of failing test names with that commit's short SHA.
2. **Run the same suite after the change** and diff the two name lists.
3. **Report the diff.** Say "clean against the baseline" only when no name
   fails after that did not fail before. Name each pre-existing failure with
   its record or say it has none.
4. **A test fixed by the change** moves off the list and is reported as fixed.
   A flaky name is rerun alone, and its result is reported beside the baseline.
5. **No baseline run** means the report says "baseline not measured" and gives
   the post-change failures as the whole list.

## A single reading is a dated observation

One read of a state (a log tail, a pod list, a queue depth, a green check, an
empty search) tells what the thing was at that moment (COI-1286). Report it
as an observation with its time and source, and let a standing condition wait
for a second reading at another time or a source that holds history.

1. **Stamp the reading.** Give the UTC time (`date -u`) and the command or
   surface that produced it: "as of 09:12Z, `kubectl get pods` lists 3 Running".
2. **Spot the present-tense tell.** A sentence carrying `is`, `are`, `has`,
   `currently`, `now`, `still`, `always`, `never`, `no longer`, or `stopped`
   about a live system, with no stamp beside it, is a standing claim. Restate
   it as the dated observation, or find the second reading that earns it.
3. **A window is an observation of that window.** "Zero errors in the last 400
   lines" covers those lines, and "no pushes in 7 days" covers the days the log
   reached.
4. **Say what would change it.** One clause names the reading that would
   overturn the report, such as a later tail or the owner's own record.

## A derived view states what it omits

A derived view (a summary, a count, a generated index, a filtered list, a
search result) holds part of its source and leaves the rest (COI-1488). Ask it
"complete with respect to what?" and put the answer beside it.

1. **Name the source and the cut.** Say which items, fields, window, or sizes
   the view leaves out, such as "the first 25 of 40" or "pods in one namespace".
2. **Compare the view to its source.** Count both, diff the name lists, or list
   the items the view omits, and paste the comparison.
3. **Or make the drop raise.** A builder that meets an item it cannot place
   fails with that item's name, so a drop stops the run where it happens.
4. **A view that did neither** is reported as "a view of <its scope>", never
   as the whole.
