<script lang="ts">
  import Icon from "./Icon.svelte";
  import { backCloses } from "../lib/back.svelte";
  import { app, closable, closeSeatNow } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";
  import { tip } from "../lib/tip";

  // Close for a seat that is fully idle (COI-3488). One tap asks, a second ends it.
  // `where` keeps the question to the control that was tapped: a row (an icon), or the seat's own view.
  let { session, needsKai, where }: { session: Session; needsKai: boolean; where: "row" | "view" } = $props();
  const key = $derived(`${where}:${session.id}`);
  const offered = $derived(closable(session, needsKai));
  const asking = $derived(offered && app.closing === key);
</script>

{#if asking}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <span class="ask" role="group" use:backCloses={() => (app.closing = null)} aria-label={`Close ${session.identity}?`} class:row={where === "row"} onkeydown={(event) => { if (event.key !== "Escape") return; event.preventDefault(); app.closing = null; }}>
    <span class="words">Close {session.identity}?</span>
    <button type="button" class="yes" onclick={() => closeSeatNow(session)}>Close it</button>
    <button type="button" class="no" onclick={() => (app.closing = null)}>Keep</button>
  </span>
{:else if offered && where === "row"}
  <button type="button" class="icon-button close" aria-label={`Close ${session.identity}`} use:tip={`Close ${session.identity}`} onclick={() => (app.closing = key)}><Icon name="close" /></button>
{:else if offered}
  <button type="button" class="seat-row close" onclick={() => (app.closing = key)}><Icon name="close" />Close {session.identity}</button>
{/if}

<style>
  button:not(.icon-button) { min-height: 44px; min-width: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  button:hover, button:focus-visible { border-color: var(--danger); color: var(--danger-text); }
  .ask { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
  .words { font-size: 13px; color: var(--muted); }
  .yes { border-color: var(--danger); color: var(--danger-text); }
  /* The question takes its own line inside the row. */
  .ask.row { flex: 1 0 100%; justify-content: flex-end; padding: 0 8px 8px; }
  .ask { animation: fade-in 150ms var(--ease-arrive); }
</style>
