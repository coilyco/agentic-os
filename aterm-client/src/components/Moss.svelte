<script lang="ts">
  import { onMount } from "svelte";
  import { paintMoss, type MossPalette } from "../lib/moss";

  // Moss over a whole strip, behind its controls (COI-4120). Decoration: hidden, still, and no pointer.
  let { seed }: { seed: number } = $props();
  let box = $state<HTMLSpanElement>();
  let canvas = $state<HTMLCanvasElement>();

  onMount(() => {
    let painted = { width: -1, height: 0 };
    let frame = 0;
    const paint = () => {
      frame = 0;
      if (!box || !canvas) return;
      const { clientWidth: width, clientHeight: height } = box;
      // Grown ahead, so a new line or a dragged window edge shows moss already drawn.
      if (width <= painted.width && height <= painted.height) return;
      painted = { width: Math.max(painted.width, Math.ceil(width / 160) * 160), height: Math.max(painted.height, Math.ceil(height / 64) * 64) };
      const style = getComputedStyle(box);
      const colors = [0, 1, 2, 3, 4, 5].map((n) => style.getPropertyValue(`--moss-${n}`).trim()) as unknown as MossPalette;
      paintMoss(canvas, painted.width, painted.height, seed, colors, window.devicePixelRatio || 1);
    };
    const later = () => (frame ||= requestAnimationFrame(paint));
    const sized = new ResizeObserver(later);
    sized.observe(box!);
    const themed = new MutationObserver(() => {
      painted = { width: -1, height: 0 };
      later();
    });
    themed.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    paint();
    return () => {
      cancelAnimationFrame(frame);
      sized.disconnect();
      themed.disconnect();
    };
  });
</script>

<span class="moss" aria-hidden="true" bind:this={box}><canvas bind:this={canvas}></canvas></span>

<style>
  /* The six greens of Kai's pick, dimmed for dark. */
  .moss { position: absolute; inset: 0; overflow: hidden; pointer-events: none; z-index: -1; --moss-0: #112709; --moss-1: #214a18; --moss-2: #325a1f; --moss-3: #3f7225; --moss-4: #4a7b2a; --moss-5: #749d3e; }
  :global(:root[data-theme="light"]) .moss { --moss-0: #163412; --moss-1: #2d6420; --moss-2: #447a2a; --moss-3: #569a32; --moss-4: #62a338; --moss-5: #9dd353; }
  .moss::after { content: ""; position: absolute; inset: auto 0 0; height: 18px; background: linear-gradient(transparent, color-mix(in srgb, var(--moss-0) 80%, transparent)); }
  canvas { display: block; }
</style>
