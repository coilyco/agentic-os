<script lang="ts">
  import { reloadHere } from "../lib/reload";
</script>

<button type="button" class="button link" onclick={reloadHere}>Reload</button>

<style>
  .link { width: 100%; margin-top: 8px; justify-content: flex-start; }
  .link:hover { border-color: var(--brand); }
  .link:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
