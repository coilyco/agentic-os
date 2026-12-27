<script lang="ts">
  import Icon from "./Icon.svelte";
  import { plainTerminal } from "../lib/plain-terminal.svelte";

  // Shows the seat's own screen with no cards over it. A toggle, so its state is announced.
  let { onpicked }: { onpicked?: () => void } = $props();
</script>

{#if plainTerminal.set}
  <button type="button" class="seat-row plain" aria-pressed={plainTerminal.on} onclick={() => { plainTerminal.set?.(!plainTerminal.on); onpicked?.(); }}>
    <Icon name="terminal" />Plain terminal
  </button>
{/if}

<style>
  .plain[aria-pressed="true"] :global(svg) { color: var(--brand); }
</style>
