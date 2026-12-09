<script lang="ts">
  import type { View } from "../lib/mcp-apps";

  let { view }: { view: View } = $props();
  // AppView holds the MCP SDK and ext-apps, which outweigh the rest of the client, so it loads
  // when the first view is on screen. Seats that never call an app tool never pay for it.
  const appView = import("./AppView.svelte");
</script>

<div class="inline-view">
  {#await appView}
    <p class="note" role="status">Opening the view.</p>
  {:then { default: AppView }}
    <AppView {view} />
  {:catch}
    <!-- A browser keeps a failed dynamic import for the life of the page, so only a reload can retry it. -->
    <p class="note" role="alert">The view's code didn't load. <button type="button" onclick={() => location.reload()}>Reload the page</button></p>
  {/await}
</div>

<style>
  .inline-view { margin-top: 8px; min-width: 0; }
  .note { margin: 0; color: var(--muted); font: 400 13px var(--font-body); }
  .note button { min-height: 44px; padding: 0 12px; }
</style>
