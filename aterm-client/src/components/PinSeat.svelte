<script lang="ts">
  import Icon from "./Icon.svelte";
  import { pinnedNow, togglePinned } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";

  // Pin a seat to the top of the list (COI-3346). A toggle, so its state is announced.
  // The label carries no seat name, so a row's name stays one button to find.
  let { session }: { session: Session } = $props();
  const pinned = $derived(pinnedNow(session));
</script>

<button type="button" class="seat-row pin" aria-pressed={pinned} onclick={() => togglePinned(session)}>
  <Icon name="pin" filled={pinned} />Pin to the top
</button>

<style>
  .pin[aria-pressed="true"] :global(svg) { color: var(--brand); }
</style>
