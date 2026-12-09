<script lang="ts">
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import { tick } from "svelte";
  import CloseSeat from "./CloseSeat.svelte";
  import DuplicateSeat from "./DuplicateSeat.svelte";
  import FeedbackEntry from "./FeedbackEntry.svelte";
  import PinSeat from "./PinSeat.svelte";
  import ReloadSeat from "./ReloadSeat.svelte";
  import ViewChoice from "./ViewChoice.svelte";
  import { app, closable, needsKaiIds } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";
  import { focusSidebarButton } from "../lib/seat-sidebar.svelte";

  // Everything about one seat, at the top of its sidebar on every width (COI-4088).
  // A phone closes through the bottom sheet, with Keep under the thumb (COI-3913).
  // `sheet` is the sidebar over the seat, below the split, which a view pick puts away to show the view.
  let { session, phone, sheet, findChord, onfind, onleave }: { session: Session; phone: boolean; sheet: boolean; findChord: string; onfind: () => void; onleave: () => void } = $props();
  const needsKai = $derived(needsKaiIds().has(session.id));
</script>

<section class="settings" aria-label={`${session.identity} settings`}>
  <SeamVine seed={spotSeed(11)} edge="bottom" sides="end" reach={8} />
  <div class="actions">
  <ViewChoice labelled onpicked={sheet ? () => { onleave(); void tick().then(focusSidebarButton); } : undefined} />
  <button type="button" class="row" aria-label="Find in output" title={`Find in output (${findChord})`} onclick={() => { onleave(); onfind(); }}>
    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-width="1.6" /><path d="M10.5 10.5L14 14" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
    Find
  </button>
  <PinSeat {session} labelled />
  <DuplicateSeat {session} labelled />
  <ReloadSeat {session} />
  </div>
  {#if phone}
    {#if closable(session, needsKai)}
      <button type="button" class="row close" aria-haspopup="dialog" onclick={() => { onleave(); app.closing = `sheet:${session.id}`; }}>Close {session.identity}</button>
    {/if}
  {:else}
    <CloseSeat {session} {needsKai} where="view" />
  {/if}
  <div class="feedback"><FeedbackEntry onopen={onleave} /></div>
</section>

<style>
  /* The action buttons share the row in equal columns, and Close and Send feedback take the row whole, so every outer edge lines up (COI-4153). */
  .settings { flex: none; display: grid; gap: 8px; padding: 10px 12px; border-bottom: 1px solid var(--line); container-type: inline-size; }
  /* Two across, and an odd last button spans, so a wrapped row is an even grid and never a ragged one. The open menu, a note and the reload question are not one of the buttons, so they are left out of the count. */
  .actions { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  .actions > :global(:nth-child(odd of :not(.menu, .note, .ask)):nth-last-child(1 of :not(.menu, .note, .ask))), .actions > :global(.ask), .actions > :global(.note) { grid-column: 1 / -1; }
  /* A long pick wraps under "View" whole, so no label is cut. */
  .actions :global(.view.labelled) { white-space: normal; }
  .actions :global(.pick) { white-space: nowrap; }
  /* Wide enough for a label each, the buttons are one row of equal columns. */
  @container (min-width: 520px) {
    .actions { grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); }
    .actions > :global(:nth-child(odd of :not(.menu, .note, .ask)):nth-last-child(1 of :not(.menu, .note, .ask))) { grid-column: auto; }
  }
  .row { display: inline-flex; align-items: center; justify-content: center; gap: 8px; min-height: 44px; padding: 0 14px 0 10px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  .row:hover { border-color: var(--brand); }
  .row:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .close:hover, .close:focus-visible { border-color: var(--danger); color: var(--danger-text); }
  .settings > :global(.ask) { justify-content: center; }
  .feedback :global(.entry) { min-height: 44px; }
</style>
