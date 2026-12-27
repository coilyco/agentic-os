<script lang="ts">
  import Icon from "./Icon.svelte";
  import { app, autoResumable, resumable, resumeSeatNow, toggleAutoResume } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";

  // A seat held by its usage limit: one tap sends "continue" once the reset has passed,
  // and a switch, off until turned on, has the daemon do the same.
  // The label carries no seat name, so a row's name stays one button to find.
  let { session }: { session: Session } = $props();
  let now = $state(Date.now());
  $effect(() => {
    const timer = setInterval(() => (now = Date.now()), 10_000);
    return () => clearInterval(timer);
  });
  const offered = $derived(resumable(session, now));
  const switchable = $derived(autoResumable());
  const said = $derived(app.resumes[session.id]);
</script>

{#if offered}
  <button type="button" class="button seat-row resume" aria-label={`Resume ${session.identity}`} onclick={() => resumeSeatNow(session)}><Icon name="rotate" />Resume</button>
{/if}
{#if switchable}
  <button type="button" class="seat-row" aria-pressed={!!session.autoResume} onclick={() => toggleAutoResume(session)}><Icon name="rotate" filled={!!session.autoResume} />Resume when the limit is over</button>
{/if}
{#if said && offered}<p class="note" role="status">{said}</p>{/if}

<style>
  .seat-row[aria-pressed="true"] :global(svg) { color: var(--brand); }
  .note { margin: 0; font-size: 13px; color: var(--muted); }
</style>
