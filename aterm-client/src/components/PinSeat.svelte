<script lang="ts">
  import Icon from "./Icon.svelte";
  import { pinnedNow, togglePinned } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";
  import { tip } from "../lib/tip";

  // Pin a seat to the top of the list (COI-3346). A toggle, so its state is announced.
  // The label carries no name, so a row's name stays one button to find.
  let { session }: { session: Session } = $props();
  const pinned = $derived(pinnedNow(session));
</script>

<button type="button" class="icon-button outlined pin" aria-pressed={pinned} aria-label="Pin to the top" use:tip={pinned ? "Pinned. Select to unpin." : "Pin to the top"} onclick={() => togglePinned(session)}>
  <Icon name="pin" filled={pinned} />
</button>

<style>
  .pin[aria-pressed="true"] { color: var(--brand); }
</style>
