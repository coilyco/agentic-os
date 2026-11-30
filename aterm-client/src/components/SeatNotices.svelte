<script lang="ts">
  import type { Session } from "../lib/protocol";
  import { app, dismissNotice, reconnecting } from "../lib/app.svelte";
  import { noticeKey } from "../lib/harness-state";

  // The warnings a seat's harness printed for Kai, held until she dismisses one or the
  // daemon sees it clear (COI-4116). Shown on a phone too, where the header folds away.
  let { session }: { session: Session } = $props();

  const notices = $derived(session.notices ?? []);
  const canDismiss = $derived(!!app.connection?.dismissNotice && app.connection.canDismissNotice === true && app.typing.allowed && !reconnecting());
  const refusal = $derived(app.noticeRefusal[session.id] ?? "");
</script>

{#if notices.length || refusal}
  <section class="notices" aria-label={`Warnings from ${session.identity}'s ${session.seat}`}>
    <ul>
      {#each notices as notice (notice.text)}
        {@const pending = app.noticeDismissing[noticeKey(session.id, notice.text)] === true}
        <li>
          <span class="mark" aria-hidden="true">⚠</span>
          <span class="text">{notice.text}</span>
          {#if pending}
            <span class="wait" role="status">Dismissing</span>
          {:else if canDismiss}
            <button type="button" aria-label={`Dismiss warning: ${notice.text}`} onclick={() => dismissNotice(session.id, notice.text)}>Dismiss</button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if refusal}<p class="refused" role="status">{refusal}</p>{/if}
  </section>
{/if}

<style>
  .notices { flex: 1 1 100%; align-self: stretch; display: flex; flex-direction: column; gap: 4px; padding: 6px 10px; border-radius: 6px; border: 1px solid var(--warn); background: var(--warn-fill); color: var(--warn-text); }
  ul { display: flex; flex-direction: column; gap: 4px; margin: 0; padding: 0; list-style: none; }
  li { display: flex; align-items: center; gap: 8px; min-width: 0; font-size: 14px; line-height: 1.35; }
  .mark { flex: none; }
  .text { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; }
  .wait { flex: none; font-size: 13px; }
  button { flex: none; min-height: 44px; min-width: 44px; padding: 0 12px; border-radius: 8px; border: 1px solid currentColor; background: transparent; color: inherit; font: 600 13px var(--font-body); }
  .refused { margin: 0; font-size: 13px; }
</style>
