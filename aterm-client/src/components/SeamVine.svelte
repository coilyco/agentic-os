<script lang="ts">
  import { MediaQuery } from "svelte/reactivity";
  import Vine from "./Vine.svelte";

  // A phone's structural hairline, drawn as the vine (COI-4130). Wider screens keep the line,
  // and get no element at all. The parent keeps its border for spacing, which goes clear.
  let {
    seed,
    edge = "bottom",
    sides = edge === "bottom" ? "end" : "start",
    reach = 8,
  }: { seed: number; edge?: "top" | "bottom"; sides?: "end" | "start"; reach?: number } = $props();
  const phone = new MediaQuery("(max-width: 720px)");
</script>

{#if phone.current}<span class="seam-vine" class:top={edge === "top"} class:bottom={edge === "bottom"} aria-hidden="true"><Vine {seed} shape="rule" {sides} {reach} /></span>{/if}

<style>
  .seam-vine { position: absolute; left: 0; right: 0; bottom: -1px; pointer-events: none; z-index: 2; }
  .seam-vine.top { top: -1px; bottom: auto; }
  /* Doubled, to outweigh the parent's own scoped border rule. */
  :global(:has(> .seam-vine.seam-vine.seam-vine)) { position: relative; }
  :global(:has(> .seam-vine.seam-vine.bottom)) { border-bottom-color: transparent; }
  :global(:has(> .seam-vine.seam-vine.top)) { border-top-color: transparent; }
</style>
