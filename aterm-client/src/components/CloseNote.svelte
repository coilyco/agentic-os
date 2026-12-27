<script lang="ts">
  import Icon from "./Icon.svelte";
  import { app, closeAnyway, dismissCloseNote, reopenClosed } from "../lib/app.svelte";
  import { tip } from "../lib/tip";

  // What the daemon answered to a Close, beside whichever list the Close was tapped in.
</script>

{#if app.closeNote}
  <p class="said" role="status">{app.closeNote}</p>
  <div class="actions">
    {#if app.closeAction?.kind === "force"}
      <button type="button" class="button danger" onclick={closeAnyway}>Close anyway</button>
      <button type="button" class="button" onclick={dismissCloseNote}>Keep</button>
    {:else}
      {#if app.closeAction?.kind === "reopen"}<button type="button" class="icon-button outlined" aria-label="Reopen" use:tip={"Reopen"} onclick={reopenClosed}><Icon name="reopen" /></button>{/if}
      <button type="button" class="icon-button outlined" aria-label="Dismiss" use:tip={"Dismiss"} onclick={dismissCloseNote}><Icon name="close" /></button>
    {/if}
  </div>
{/if}

<style>
  .said { margin: 0 10px; color: var(--muted); font-size: 14px; }
  .actions { display: flex; gap: 8px; margin: 4px 10px 8px; }
</style>
