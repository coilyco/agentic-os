<script lang="ts">
  import { duplicable, duplicateHeld, duplicateSeatNow } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";

  // Duplicate starts another seat with this one's role and harness, on the same host (COI-3742).
  // It copies no conversation, and the app moves to the new seat as any launch does.
  // `labelled` is the seat sidebar's button, which says the word. A row carries the icon alone.
  // The label carries no name, so a row's name stays one button to find (as PinSeat does).
  let { session, labelled = false }: { session: Session; labelled?: boolean } = $props();
  const held = $derived(duplicateHeld(session));
</script>

{#if duplicable(session)}
  <button
    type="button"
    class="duplicate"
    class:labelled
    disabled={held !== null}
    aria-label="Duplicate this seat"
    title={held ?? `Start another ${session.role} on ${session.seat}, with a fresh conversation`}
    onclick={() => duplicateSeatNow(session)}
  >
    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
      <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" fill="none" stroke="currentColor" stroke-width="1.4" />
      <path d="M10.5 3.5v-.5A1.5 1.5 0 0 0 9 1.5H3A1.5 1.5 0 0 0 1.5 3v6A1.5 1.5 0 0 0 3 10.5h.5" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" />
    </svg>
    {#if labelled}<span aria-hidden="true">Duplicate</span>{/if}
  </button>
{/if}

<style>
  .duplicate { flex: none; display: inline-flex; align-items: center; justify-content: center; width: 44px; min-height: 44px; border-radius: 8px; border: 1px solid transparent; background: transparent; color: var(--muted); }
  .duplicate:hover, .duplicate:focus-visible { border-color: var(--control-line); color: var(--text); }
  .duplicate.labelled { width: auto; gap: 8px; padding: 0 14px 0 10px; border-color: var(--control-line); color: var(--text); font: 600 13px var(--font-body); }
  .duplicate.labelled:hover, .duplicate.labelled:focus-visible { border-color: var(--brand); }
  .duplicate:disabled { opacity: 0.6; cursor: progress; }
</style>
