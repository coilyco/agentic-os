<script lang="ts">
  import { openConfiguration } from "../lib/app.svelte";

  /** Called after the Roles screen opens, so a phone's open menu can put itself away. */
  let { onopen }: { onopen?: () => void } = $props();
</script>

<button type="button" class="button link" onclick={() => { openConfiguration(); onopen?.(); }}>Roles</button>

<style>
  .link { width: 100%; margin-top: 8px; justify-content: flex-start; }
  .link:hover { border-color: var(--brand); }
  .link:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
