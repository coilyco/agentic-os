<script lang="ts">
  import { app, retryHeld, retryLaunch } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";

  // Runs a failed launch again, beside the reason it failed (COI-6296). While it runs the
  // button says so, and a second failure leaves the new reason on the row.
  let { session }: { session: Session } = $props();
  const held = $derived(retryHeld(session));
  const running = $derived(app.launches[session.role]?.state === "starting");
</script>

{#if app.connection?.canLaunch}
  <button type="button" class="button retry" aria-label={running ? `Retrying ${session.identity}` : `Retry ${session.identity}`} aria-disabled={held !== null} disabled={held !== null} title={held && !running ? held : undefined} onclick={() => retryLaunch(session)}>{running ? "Retrying" : "Retry"}</button>
{/if}

<style>
  .retry { flex: none; min-width: 44px; border-color: var(--warn); }
  .retry:disabled { opacity: 0.7; }
</style>
