<script lang="ts">
  import DraftList from "./DraftList.svelte";
  import { app, attachedDrafts } from "../lib/app.svelte";
  import { draftsAt } from "../lib/stash";
  import type { Session } from "../lib/protocol";

  // The stashed drafts a seat's composer offers back, folded to one row (COI-5489).
  let { session }: { session: Session } = $props();
  let open = $state(false);
  const drafts = $derived(draftsAt(attachedDrafts(), app.sessions, session));
</script>

{#if drafts.length}
  <section aria-label="Stashed drafts for this seat">
    <button type="button" class="button" aria-expanded={open} onclick={() => (open = !open)}>{drafts.length === 1 ? "1 stashed draft" : `${drafts.length} stashed drafts`}</button>
    {#if open}<div class="list"><DraftList {drafts} /></div>{/if}
  </section>
{/if}

<style>
  /* Never squeezed by the panel's column, which would spill the list over the terminal. */
  section { position: relative; z-index: 1; flex: none; display: flex; flex-direction: column; align-items: flex-start; gap: 8px; min-width: 0; padding: 4px 12px; background: var(--surface); color: var(--text); font-family: var(--font-display); }
  section > .button { min-height: 44px; }
  .list { align-self: stretch; min-width: 0; max-height: 40dvh; overflow-y: auto; overscroll-behavior: contain; padding: 2px; }
</style>
