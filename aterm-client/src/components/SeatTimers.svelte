<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { tick } from "svelte";
  import { app } from "../lib/app.svelte";
  import { backCloses } from "../lib/back.svelte";
  import type { SeatTimer, Session } from "../lib/protocol";
  import { dueText } from "../lib/seat-timers";
  import { clockTime, now } from "../lib/when.svelte";

  // A seat's pending daemon timers, with a cancel. A cancel cannot be undone,
  // so one tap asks and a second does it, with Keep holding focus.
  let { session }: { session: Session } = $props();
  const cancel = $derived(app.connection?.cancelTimer);
  const timers = $derived(session.timers ?? []);
  let asking = $state<string | null>(null);
  let sending = $state<string | null>(null);
  let note = $state("");
  let refused = $state(false);
  let root = $state<HTMLElement>();
  let keep = $state<HTMLButtonElement>();

  // Another seat starts clean.
  const seat = $derived(session.id);
  $effect(() => {
    void seat;
    asking = null;
    note = "";
  });

  async function ask(timer: SeatTimer): Promise<void> {
    asking = timer.id;
    note = "";
    await tick();
    keep?.focus();
  }

  async function confirm(timer: SeatTimer): Promise<void> {
    if (!cancel) return;
    asking = null;
    sending = timer.id;
    // The row goes when the host lists the seat again, so focus waits on the section.
    root?.focus();
    try {
      await cancel(timer.id);
      refused = false;
      note = "Timer cancelled.";
    } catch (error) {
      refused = true;
      note = `Not cancelled. ${error instanceof Error ? error.message : String(error)}`;
    } finally {
      sending = null;
    }
  }
</script>

{#if cancel}
  <section class="timers" aria-label={`${session.identity} timers`} tabindex="-1" bind:this={root}>
    <h3>Timers</h3>
    {#if timers.length === 0}
      <p class="none">None pending</p>
    {:else}
      <ul>
        {#each timers as timer (timer.id)}
          {@const at = clockTime(timer.due, now())}
          <li>
            <div class="what">
              <span class="when">{dueText(timer.due, now())} <span class="clock mono">{at}</span></span>
              {#if timer.note}<span class="first"><UtcText text={timer.note} /></span>{/if}
            </div>
            {#if asking === timer.id}
              <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
              <span class="confirm" role="group" use:backCloses={() => (asking = null)} aria-label={`Cancel the timer due ${at}?`} onkeydown={(event) => { if (event.key !== "Escape") return; event.preventDefault(); asking = null; }}>
                <span class="words">Cancel it? {session.identity} will not be woken.</span>
                <button type="button" class="yes" onclick={() => confirm(timer)}>Cancel timer</button>
                <button type="button" bind:this={keep} onclick={() => (asking = null)}>Keep</button>
              </span>
            {:else if app.typing.allowed}
              <button type="button" aria-label={`Cancel the timer due ${at}`} disabled={sending === timer.id} onclick={() => ask(timer)}>{sending === timer.id ? "Cancelling" : "Cancel"}</button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if note}<p class="result" class:refused role="status">{note}</p>{/if}
  </section>
{/if}

<style>
  .timers { padding: 8px 10px; border-bottom: 1px solid var(--line); }
  .timers:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  h3 { margin: 0; font: 600 13px var(--font-body); color: var(--text-soft); }
  ul { margin: 0; padding: 0; list-style: none; }
  li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 8px; padding: 6px 0; }
  li + li { border-top: 1px solid var(--line); }
  .what { flex: 1 1 130px; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .when { font-size: 13px; color: var(--text); }
  .clock { margin-left: 4px; font-size: 12px; color: var(--muted); }
  /* Not `.note` or `.ask`: the menu around this styles those for its own rows. */
  .first { font-size: 12px; color: var(--muted); overflow-wrap: anywhere; }
  .none, .result { margin: 4px 0 0; font-size: 12px; color: var(--muted); }
  .result.refused { color: var(--warn-text); }
  button { min-height: 44px; min-width: 44px; padding: 0 12px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  button:hover:not(:disabled), button:focus-visible { border-color: var(--brand); }
  button:disabled { opacity: 0.45; }
  .confirm { flex-basis: 100%; display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
  .words { flex-basis: 100%; font-size: 13px; color: var(--muted); }
  .yes { border-color: var(--danger-text); color: var(--danger-text); }
</style>
