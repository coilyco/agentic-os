<script lang="ts">
  import { SIDEBAR_BUTTON, seatSidebar } from "../lib/seat-sidebar.svelte";

  // The one way into a seat's settings and side panel, at the seat view's top right on every width (COI-4088).
  const label = $derived(`${seatSidebar.open ? "Close" : "Open"} ${seatSidebar.identity ? `${seatSidebar.identity}'s` : "the seat's"} sidebar`);
</script>

{#if seatSidebar.toggle}
  <button type="button" id={SIDEBAR_BUTTON} class="toggle" aria-expanded={seatSidebar.open} aria-controls="side-panel" aria-label={label} title={label} onclick={() => seatSidebar.toggle?.()}>
    <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false"><rect x="3.5" y="4.5" width="17" height="15" rx="2" fill="none" stroke="currentColor" stroke-width="1.8" /><path d="M14.5 4.5v15M16.8 8.5h1.6M16.8 11.5h1.6M16.8 14.5h1.6" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" /></svg>
  </button>
{/if}

<style>
  .toggle { position: relative; flex: none; width: 44px; height: 44px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: 1px solid var(--control-line); border-radius: 8px; background: transparent; color: var(--text-soft); }
  .toggle:hover { color: var(--text); border-color: var(--brand); }
  .toggle[aria-expanded="true"] { color: var(--text); border-color: var(--brand); background: color-mix(in srgb, var(--brand) 16%, var(--ground)); }
  .toggle:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
