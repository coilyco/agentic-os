<script lang="ts">
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import { tick } from "svelte";
  import CloseSeat from "./CloseSeat.svelte";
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
  <ViewChoice labelled onpicked={sheet ? () => { onleave(); void tick().then(focusSidebarButton); } : undefined} />
  <button type="button" class="row" aria-label="Find in output" title={`Find in output (${findChord})`} onclick={() => { onleave(); onfind(); }}>
    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-width="1.6" /><path d="M10.5 10.5L14 14" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
    Find
  </button>
  <PinSeat {session} labelled />
  <ReloadSeat {session} />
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
  .settings { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 10px 12px; border-bottom: 1px solid var(--line); }
  .row { display: inline-flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 14px 0 10px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  .row:hover { border-color: var(--brand); }
  .row:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .close:hover, .close:focus-visible { border-color: var(--danger); color: var(--danger-text); }
  /* Send feedback takes the full row, so a reason it cannot send reads under it. */
  .feedback { flex-basis: 100%; }
  .feedback :global(.entry) { min-height: 44px; }
  .settings :global(.note) { flex-basis: 100%; }
</style>
