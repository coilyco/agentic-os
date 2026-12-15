<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { moreText } from "../lib/seat-fold";

  // The row that holds a machine's other seats (COI-5263). Folded, it still says how many want a person,
  // and glows as a waiting seat's own row does, so shutting the fold hides no ask.
  let { machine, label, count, waiting = 0, open, controls, ontoggle }: {
    machine: string;
    label: string;
    count: number;
    waiting?: number;
    open: boolean;
    controls: string;
    ontoggle: () => void;
  } = $props();
</script>

<button
  type="button"
  class="fold"
  data-machine={machine}
  data-glow={waiting > 0 && !open && app.alerts.visual}
  aria-expanded={open}
  aria-controls={controls}
  aria-label={`${moreText(count)} seats on ${label}${waiting ? `, ${waiting} waiting` : ""}`}
  onclick={ontoggle}
>
  <span class="n">{count}<span class="word">&nbsp;more</span></span>
  {#if waiting}<span class="needs"><span class="num">{waiting}</span><span class="word">&nbsp;waiting</span></span>{/if}
  <svg class="chevron" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
</button>

<style>
  .fold { width: 100%; min-height: 44px; display: flex; align-items: center; gap: 8px; padding: 0 10px; border: none; border-radius: 8px; background: transparent; color: var(--text-soft); font: 600 13px var(--font-body); text-align: left; }
  .fold:hover { background: var(--hover); }
  .fold:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  /* The same amber outline a waiting seat's row wears (COI-4134). */
  .fold[data-glow="true"] { background: var(--warn-fill); box-shadow: inset 0 0 0 1px var(--warn); }
  .needs { flex: 1; min-width: 0; color: var(--warn-text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .chevron { flex: none; margin-left: auto; color: var(--muted); transition: transform 0.15s; }
  .fold[aria-expanded="true"] .chevron { transform: rotate(180deg); }
  @media (prefers-reduced-motion: reduce) { .chevron { transition: none; } }
  /* Icons only: the count and a dot for waiting, with the words in the accessible name. */
  :global(.sidebar[data-mode="icons"]) .fold { flex-direction: column; justify-content: center; gap: 2px; padding: 4px 0; }
  :global(.sidebar[data-mode="icons"]) .fold .word { display: none; }
  :global(.sidebar[data-mode="icons"]) .fold .chevron { margin: 0; }
  :global(.sidebar[data-mode="icons"]) .fold .needs { flex: none; }
</style>
