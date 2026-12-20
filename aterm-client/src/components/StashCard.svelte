<script lang="ts">
  import Icon from "./Icon.svelte";
  import DraftList from "./DraftList.svelte";
  import { app, seeDrafts } from "../lib/app.svelte";
  import { stashedLine } from "../lib/stash";
  import type { StashedDraft } from "../lib/protocol";

  // One quiet line that a draft was stashed out of its box, on every view until put away (COI-5489).
  // Putting it away keeps the draft, which its seat's composer still offers.
  let { unseen }: { unseen: readonly StashedDraft[] } = $props();
  let open = $state(false);
</script>

<section class="card" aria-label="Stashed drafts">
  <div class="head">
    <p class="line">{stashedLine(unseen, app.roles)}</p>
    <button type="button" class="button" aria-expanded={open} onclick={() => (open = !open)}>{open ? "Hide" : "Show"}</button>
    <button type="button" class="icon-button" aria-label="Dismiss the stashed draft line" onclick={() => seeDrafts(unseen)}><Icon name="close" /></button>
  </div>
  {#if open}<DraftList drafts={unseen} />{/if}
</section>

<style>
  .card { display: flex; flex-direction: column; gap: 8px; padding: 2px 2px 2px 12px; border-radius: 10px; border: 1px solid var(--line); background: var(--surface); color: var(--text); font-family: var(--font-display); }
  .card :global(ul), .card :global(.refusal) { margin-right: 10px; margin-bottom: 8px; }
  .head { display: flex; align-items: center; gap: 8px; }
  .line { flex: 1; min-width: 0; margin: 0; font-size: 14px; overflow-wrap: anywhere; }
  .head .button { min-height: 44px; }
</style>
