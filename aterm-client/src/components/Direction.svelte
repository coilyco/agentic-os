<script lang="ts">
  import Creature from "./Creature.svelte";
  import type { Party } from "../lib/direction";

  // A message header: who it is from, an arrow, who it is to (COI-4168). "You" is the person
  // looking, never a name, so every user reads their own messages the same way.
  let { from, to, colorOf, size = 24 }: { from: Party; to: Party; colorOf: (role: string) => string; size?: number } = $props();
</script>

{#snippet end(party: Party)}
  <span class="end">
    {#if party.kind === "human"}
      <svg class="human" viewBox="0 0 24 24" width={size} height={size} aria-hidden="true" focusable="false"><circle cx="12" cy="9.5" r="3.6" fill="currentColor" /><path d="M4.8 20c.5-4 3.4-6 7.2-6s6.7 2 7.2 6z" fill="currentColor" /></svg>
      <span class="name">You</span>
    {:else if party.kind === "treehouse"}
      <!-- The daemon's own lines take the app icon and no words (COI-4505). -->
      <img class="treehouse" src={`${import.meta.env.BASE_URL}icon.svg`} width={size} height={size} alt="Treehouse" />
    {:else}
      <!-- A seat the host no longer lists has no creature, so it takes the plain swatch. -->
      <Creature role={party.known ? party.role : "?"} color={party.known ? colorOf(party.role) : "var(--muted)"} {size} />
      <span class="name">{party.name}</span>
    {/if}
  </span>
{/snippet}

<span class="by" data-direction>
  {@render end(from)}
  <svg class="arrow" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true" focusable="false"><path d="M2.5 8h11M9.5 4l4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" /></svg>
  <span class="visually-hidden">to</span>
  {@render end(to)}
</span>

<style>
  .by { display: flex; align-items: center; gap: 6px; min-width: 0; margin-bottom: 2px; font: 600 13px var(--font-body); color: var(--text); }
  .end { display: inline-flex; align-items: center; gap: 6px; min-width: 0; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .arrow { flex: none; color: var(--muted); }
  .treehouse { flex: none; border-radius: 22%; }
  /* The person's own icon, framed as a creature is and in the brand colour Kai's messages already carry. */
  .human { flex: none; box-sizing: border-box; padding: 8%; border-radius: 22%; color: var(--brand); background: color-mix(in srgb, var(--brand) 18%, var(--ground)); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--brand) 55%, transparent); }
  .visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
