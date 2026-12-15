<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";

  // One machine on the overview (COI-5139): pinned is open, any other is a fold.
  // The fold says its seat count and waiting seats, so shutting it hides none.
  let { id, label, detail, waiting = 0, pinned, locked, open, ontoggle, onpin, children }: {
    id: string;
    label: string;
    detail: string;
    waiting?: number;
    pinned: boolean;
    /** Open and not foldable: pinned, or the one machine left unfolded. */
    locked: boolean;
    open: boolean;
    ontoggle: () => void;
    onpin: () => void;
    children: Snippet;
  } = $props();
</script>

<section class="machine" data-pinned={pinned} data-open={locked || open} aria-labelledby={`machine-${id}`}>
  <div class="head">
    <h2 id={`machine-${id}`}>
      {#if locked}
        <span class="title">
          <span class="name">{label}</span>
          <span class="detail">{detail}</span>
          {#if waiting}<span class="waiting">{waiting} waiting</span>{/if}
        </span>
      {:else}
        <button type="button" class="title fold-toggle" aria-expanded={open} aria-controls={`machine-body-${id}`} onclick={ontoggle}>
          <span class="name">{label}</span>
          <span class="detail">{detail}</span>
          {#if waiting}<span class="waiting">{waiting} waiting</span>{/if}
          <svg class="chevron" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
        </button>
      {/if}
    </h2>
    <button type="button" class="pin" aria-pressed={pinned} aria-label={`Pin ${label} to the top`} onclick={onpin}><Icon name="pin" filled={pinned} /></button>
  </div>
  {#if locked || open}<div class="body" id={`machine-body-${id}`}>{@render children()}</div>{/if}
</section>

<style>
  .machine { display: flex; flex-direction: column; gap: 6px; }
  .machine:not([data-open="true"]) { border-bottom: 1px solid var(--line); }
  .head { display: flex; align-items: center; gap: 4px; }
  h2 { flex: 1; min-width: 0; margin: 0; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .title { width: 100%; min-height: 44px; display: flex; align-items: center; gap: 8px; padding: 0 4px; }
  .fold-toggle { border: none; border-radius: 8px; background: transparent; color: inherit; font: inherit; letter-spacing: inherit; text-transform: inherit; text-align: left; }
  .fold-toggle:hover { background: var(--hover); }
  .fold-toggle:focus-visible, .pin:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .name { flex: none; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .detail { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 400 12px var(--font-body); letter-spacing: 0; text-transform: none; }
  .waiting { flex: none; font: 600 12px var(--font-body); letter-spacing: 0; text-transform: none; color: var(--warn-text); }
  .chevron { flex: none; margin-left: auto; color: var(--muted); transition: transform 0.15s; }
  .fold-toggle[aria-expanded="true"] .chevron { transform: rotate(180deg); }
  @media (prefers-reduced-motion: reduce) { .chevron { transition: none; } }
  .pin { flex: none; width: 44px; height: 44px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: none; border-radius: 8px; background: transparent; color: var(--muted); }
  .pin:hover { background: var(--hover); color: var(--text); }
  .pin[aria-pressed="true"] { color: var(--brand); }
  .body { display: flex; flex-direction: column; gap: 18px; }
</style>
