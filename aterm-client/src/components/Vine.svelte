<script lang="ts">
  import { onMount } from "svelte";
  import { vinePath } from "../lib/vine";

  // A vine along one of the transcript's vertical edges (COI-3898). Decoration only: it is
  // hidden from assistive tech, takes no pointer, and sits in a zero-width slot on the line.
  // `across` lays the same vine on a horizontal line, for a phone (a sample, COI-3898).
  let { seed, sides = "both", across = false }: { seed: number; sides?: "both" | "end"; across?: boolean } = $props();

  let host: HTMLDivElement;
  let height = $state(0);
  const vine = $derived(height ? vinePath(seed, height, sides) : null);

  onMount(() => {
    // Rounded, so a resize redraws the vine only when it has grown or shrunk a step.
    const read = () => {
      const box = host.getBoundingClientRect();
      height = Math.ceil((across ? box.width : box.height) / 48) * 48;
    };
    read();
    const observer = new ResizeObserver(read);
    observer.observe(host);
    return () => observer.disconnect();
  });
</script>

<div class="vine" class:across bind:this={host} aria-hidden="true">
  {#if vine}
    <svg width="24" height={height} viewBox={`0 0 24 ${height}`} focusable="false">
      <path class="stem" d={vine.stem} pathLength="1" />
      {#each vine.tendrils as tendril, index (index)}
        <path class="tendril" d={tendril} />
      {/each}
      {#each vine.leaves as leaf, index (index)}
        <path class="leaf" d={leaf.d} transform={leaf.transform} style={`--delay: ${Math.min(index * 30, 1200)}ms`} />
      {/each}
    </svg>
  {/if}
</div>

<style>
  .vine { position: relative; width: 0; flex: none; align-self: stretch; pointer-events: none; z-index: 2; }
  svg { position: absolute; top: 0; left: -12px; overflow: visible; }
  .stem { fill: none; stroke: var(--vine-stem); stroke-width: 2.4; stroke-linecap: round; }
  .tendril { fill: none; stroke: var(--vine-stem); stroke-width: 1.3; stroke-linecap: round; }
  .leaf { fill: var(--vine-leaf); opacity: 0.9; }
  @media (prefers-reduced-motion: no-preference) {
    .stem { stroke-dasharray: 1; stroke-dashoffset: 1; animation: grow 1.6s ease-out forwards; }
    .leaf, .tendril { opacity: 0; animation: bud 600ms ease-out var(--delay, 900ms) forwards; }
  }
  @keyframes grow { to { stroke-dashoffset: 0; } }
  @keyframes bud { to { opacity: 0.9; } }
  /* Across: the vertical vine turned onto the line, centred on it. */
  .vine.across { width: auto; height: 0; }
  .vine.across svg { left: 0; transform-origin: 0 0; transform: translateY(12px) rotate(-90deg); }
  .vine.across { display: none; }
  /* Desktop only until a phone sample is approved (COI-3898). */
  @media (max-width: 720px) {
    .vine:not(.across) { display: none; }
    .vine.across { display: block; }
  }
</style>
