<script lang="ts">
  import Icon from "./Icon.svelte";
  import { duplicable, duplicateHeld, duplicateSeatNow } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";
  import { tip } from "../lib/tip";

  // Duplicate starts another seat with this one's role and harness, on the same host (COI-3742).
  // It copies no conversation, and the app moves to the new seat as any launch does.
  // The label carries no name, so a row's name stays one button to find (as PinSeat does).
  let { session, outlined = false }: { session: Session; outlined?: boolean } = $props();
  const held = $derived(duplicateHeld(session));
</script>

{#if duplicable(session)}
  <!-- A disabled button takes no hover, so the held reason stays a native title. -->
  <button
    type="button"
    class="icon-button duplicate"
    class:outlined
    disabled={held !== null}
    aria-label="Duplicate this seat"
    title={held ?? undefined}
    use:tip={held ? "" : `Duplicate: another ${session.role} on ${session.seat}, with a fresh conversation`}
    onclick={() => duplicateSeatNow(session)}
  >
    <Icon name="duplicate" />
  </button>
{/if}

<style>
  .duplicate:disabled { cursor: progress; }
</style>
