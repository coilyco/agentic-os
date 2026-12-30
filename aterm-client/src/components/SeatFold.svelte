<script lang="ts">
  import { moreText } from "../lib/seat-fold";

  // The row that holds a machine's other seats (COI-5263). A seat waiting on a person is never in it (COI-6419).
  let { machine, label, count, open, controls, ontoggle }: {
    machine: string;
    label: string;
    count: number;
    open: boolean;
    controls: string;
    ontoggle: () => void;
  } = $props();
</script>

<button
  type="button"
  class="fold"
  data-machine={machine}
  aria-expanded={open}
  aria-controls={controls}
  aria-label={`${moreText(count)} seats on ${label}`}
  onclick={ontoggle}
>
  <span class="n">{count}<span class="word">&nbsp;more</span></span>
  <svg class="chevron" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
</button>

<style>
  .fold { width: 100%; min-height: 44px; display: flex; align-items: center; gap: 8px; padding: 0 10px; border: none; border-radius: 8px; background: transparent; color: var(--text-soft); font: 600 13px var(--font-body); text-align: left; }
  .fold:hover { background: var(--hover); }
  .fold:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .chevron { flex: none; margin-left: auto; color: var(--muted); transition: transform 0.15s; }
  .fold[aria-expanded="true"] .chevron { transform: rotate(180deg); }
  @media (prefers-reduced-motion: reduce) { .chevron { transition: none; } }
  /* Icons only: the count, with the words in the accessible name. */
  :global(.sidebar[data-mode="icons"]) .fold { flex-direction: column; justify-content: center; gap: 2px; padding: 4px 0; }
  :global(.sidebar[data-mode="icons"]) .fold .word { display: none; }
  :global(.sidebar[data-mode="icons"]) .fold .chevron { margin: 0; }
</style>
