<script lang="ts">
  import { canopy } from "../lib/theme.svelte";

  // Kai, COI-4139, treatment B: the canopy fills the blank space and the words sit on it.
  // `fill` covers a positioned parent. Without it the block takes its own room in the flow.
  let { line, detail, fill = false }: { line: string; detail: string; fill?: boolean } = $props();
</script>

<div class="canopied" class:fill>
  <img src={canopy()} alt="" aria-hidden="true" />
  <div class="words" role="status">
    <p class="line">{line}</p>
    <p class="detail">{detail}</p>
  </div>
</div>

<style>
  .canopied { position: relative; display: flex; flex-direction: column; align-items: center; justify-content: center; min-height: 420px; margin-top: 22px; padding: 24px; }
  .fill { position: absolute; inset: 0; min-height: 0; margin: 0; overflow: hidden; }
  /* A square drawing, so `contain` keeps it whole in a box too short for it. It never moves. */
  img { position: absolute; inset: 0; margin: auto; width: min(88%, 420px); height: min(100%, 420px); object-fit: contain; opacity: 0.08; }
  :global(:root[data-theme="light"]) img { opacity: 0.11; }
  .words { position: relative; display: flex; flex-direction: column; align-items: center; gap: 6px; text-align: center; }
  p { margin: 0; font-family: var(--font-body); overflow-wrap: anywhere; }
  .line { font-size: 17px; color: var(--text-soft); }
  .detail { max-width: 34ch; font-size: 13px; color: var(--muted); }
  /* A phone on its side has no room for the tall block, and the words must not start off screen. */
  @media (max-height: 500px) {
    .canopied:not(.fill) { min-height: 220px; margin-top: 0; }
  }
</style>
