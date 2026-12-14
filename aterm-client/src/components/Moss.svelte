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
      // Grown ahead, so a field gaining a line shows moss already drawn.
      if (width === painted.width && height <= painted.height) return;
      painted = { width, height: Math.ceil(height / 128) * 128 };
      const style = getComputedStyle(box);
      const read = (name: string) => style.getPropertyValue(`--moss-${name}`).trim();
      const colors: MossPalette = { deep: read("deep"), stem: read("stem"), leaf: read("leaf"), tip: read("tip"), bright: read("bright") };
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
  .moss { position: absolute; inset: 0; overflow: hidden; pointer-events: none; z-index: -1; --moss-deep: #111d0a; --moss-stem: #2b4418; --moss-leaf: #47701f; --moss-tip: #78a52c; --moss-bright: #a9ce45; }
  :global(:root[data-theme="light"]) .moss { --moss-deep: #2e481b; --moss-stem: #4a6d27; --moss-leaf: #6b9632; --moss-tip: #97bf42; --moss-bright: #c9e366; }
  canvas { display: block; }
</style>
