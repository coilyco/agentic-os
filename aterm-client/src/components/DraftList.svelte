<script lang="ts">
  import { tick } from "svelte";
  import When from "./When.svelte";
  import { app, discardDraft, restoreDraft } from "../lib/app.svelte";
  import { draftSeat, seatOf } from "../lib/stash";
  import type { StashedDraft } from "../lib/protocol";

  // Each stashed draft whole, with what can be done to it (COI-5489). Restore types it back into its
  // seat's box without sending. An ended seat has no box, so its draft can only be copied or discarded.
  let { drafts }: { drafts: readonly StashedDraft[] } = $props();
  let copied = $state("");
  let asking = $state("");
  let list = $state<HTMLElement>();

  // An acted-on entry goes when the daemon answers, taking the focus with it.
  let acted = false;
  $effect(() => {
    void drafts;
    const around = list?.parentElement?.closest("section");
    void tick().then(() => {
      if (!acted || (document.activeElement && document.activeElement !== document.body)) return;
      (list?.querySelector("button") ?? around?.querySelector("button"))?.focus();
      acted = false;
    });
  });

  async function copy(draft: StashedDraft): Promise<void> {
    try {
      await navigator.clipboard.writeText(draft.text);
      copied = draft.id;
    } catch {
      // Only a secure page may write the clipboard, and the text is there to select.
      copied = "";
    }
  }
</script>

<ul class="drafts" bind:this={list}>
  {#each drafts as draft (draft.id)}
    {@const who = draftSeat(draft, app.roles)}
    {@const live = seatOf(draft, app.sessions)}
    <li aria-label={`Stashed draft for ${who}`}>
      <p class="head"><span class="who">{who}</span>{#if !live}<span class="ended">seat ended</span>{/if}{#if draft.typedAt}<span class="age">typed <When at={draft.typedAt} tap /></span>{/if}</p>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <p class="text" tabindex="0">{draft.text}</p>
      <div class="row">
        {#if live}<button type="button" class="button primary" onclick={() => { acted = true; restoreDraft(draft.id); }}>Restore into input</button>{/if}
        <button type="button" class="button" onclick={() => void copy(draft)}>{copied === draft.id ? "Copied" : "Copy"}</button>
        {#if asking === draft.id}
          <button type="button" class="button danger" onclick={() => { acted = true; discardDraft(draft.id); }}>Delete for good</button>
          <button type="button" class="button" onclick={() => (asking = "")}>Keep</button>
        {:else}
          <button type="button" class="button" onclick={() => (asking = draft.id)}>Discard</button>
        {/if}
      </div>
    </li>
  {/each}
</ul>
{#if app.stashNotice}<p class="refusal" role="alert">{app.stashNotice}</p>{/if}

<style>
  .drafts { display: flex; flex-direction: column; gap: 10px; margin: 0; padding: 0; list-style: none; }
  li { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  p { margin: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 8px; }
  .who { min-width: 0; font-weight: 600; font-size: 15px; overflow-wrap: anywhere; }
  .age, .ended { color: var(--text-soft); font-size: 13px; }
  /* A long draft scrolls in place, so the buttons under it stay in reach. */
  .text { max-height: 22dvh; overflow-y: auto; padding: 8px 10px; border-radius: 8px; border: 1px solid var(--line); font: 400 14px/1.5 var(--font-body); white-space: pre-wrap; overflow-wrap: anywhere; }
  .text:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .row { display: flex; flex-wrap: wrap; gap: 8px; }
  .row .button { min-height: 44px; }
  .refusal { margin-top: 8px; color: var(--danger-text); font-size: 14px; }
</style>
