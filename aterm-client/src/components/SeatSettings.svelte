<script lang="ts">
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import { tick } from "svelte";
  import CloseSeat from "./CloseSeat.svelte";
  import DuplicateSeat from "./DuplicateSeat.svelte";
  import FeedbackEntry from "./FeedbackEntry.svelte";
  import Icon from "./Icon.svelte";
  import PinSeat from "./PinSeat.svelte";
  import ReloadSeat from "./ReloadSeat.svelte";
  import ViewChoice from "./ViewChoice.svelte";
  import { app, closable, needsKaiIds } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";
  import { focusSidebarButton } from "../lib/seat-sidebar.svelte";
  import { tip } from "../lib/tip";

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
  <button type="button" class="icon-button outlined" aria-label="Find in output" use:tip={`Find in output (${findChord})`} onclick={() => { onleave(); onfind(); }}><Icon name="find" /></button>
  <PinSeat {session} />
  <DuplicateSeat {session} outlined />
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
  /* View keeps its words, since it names the current pick, and takes a line. The icons share the next one edge to edge (COI-4153). */
  .settings { flex: none; display: grid; gap: 8px; padding: 10px 12px; border-bottom: 1px solid var(--line); }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; }
  .actions > :global(.view), .actions > :global(.ask), .actions > :global(.note) { flex: 1 0 100%; }
  .actions > :global(.icon-button) { flex: 1 1 44px; width: auto; }
  /* A long pick wraps under "View" whole, so no label is cut. */
  .actions :global(.view.labelled) { white-space: normal; }
  .actions :global(.pick) { white-space: nowrap; }
  .row { display: inline-flex; align-items: center; justify-content: center; gap: 8px; min-height: 44px; padding: 0 14px 0 10px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  .row:hover { border-color: var(--brand); }
  .row:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .close:hover, .close:focus-visible { border-color: var(--danger); color: var(--danger-text); }
  .settings > :global(.ask) { justify-content: center; }
  .feedback :global(.entry) { min-height: 44px; }
</style>
