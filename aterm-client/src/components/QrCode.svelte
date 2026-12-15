<script lang="ts">
  import { qrShape } from "../lib/qr-path";

  let { text, label }: { text: string; label: string } = $props();
  const shape = $derived(qrShape(text));
</script>

<!-- Black on white in both themes, because a scanner reads contrast and not the page's colors. -->
<svg class="qr" viewBox="0 0 {shape.size} {shape.size}" role="img" aria-label={label} shape-rendering="crispEdges">
  <rect width={shape.size} height={shape.size} fill="#fff" />
  <path d={shape.path} fill="#000" />
</svg>

<style>
  .qr { width: 200px; max-width: 100%; height: auto; border-radius: 8px; }
</style>
