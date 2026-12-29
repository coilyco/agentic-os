<script lang="ts">
  import { tick } from "svelte";
  import { fade, fly } from "svelte/transition";
  import { cubicIn } from "svelte/easing";
  import { backCloses } from "../lib/back.svelte";
  import { moveMs } from "../lib/motion";
  import { app, askTitleFor, openByPerson, openPage, openWaiting, waitingSeats, type Waiting } from "../lib/app.svelte";
  import { roleFor } from "../lib/sessions";
  import Creature from "./Creature.svelte";

  // One tap from anywhere on a phone to every seat that waits on Kai (COI-6294). The control
  // is absent at zero, so nothing on screen says "0 waiting".
  const seats = $derived(waitingSeats());
  let open = $state(false);
  let sheet = $state<HTMLElement | null>(null);
  // The count going to zero while the list is up takes the list with it.
  $effect(() => {
    if (seats.length === 0) open = false;
  });
  $effect(() => {
    if (open) void tick().then(() => sheet?.querySelector<HTMLButtonElement>("button.row")?.focus());
  });

  const words = (seat: Waiting): string => askTitleFor(seat.sessionId) ?? (seat.kind === "opened" ? "Opened a page" : "Left a page");
  const colorOf = (seat: Waiting): string => {
    const found = app.sessions.find((session) => session.id === seat.sessionId);
    return found ? roleFor(found, app.roles).color : "var(--muted)";
  };

  function go(seat: Waiting): void {
    open = false;
    if (seat.pageId) openPage(seat.pageId);
    else if (seat.kind === "asking") openWaiting(seat.sessionId);
    else openByPerson(seat.sessionId);
  }
</script>

{#if seats.length}
  <button type="button" class="needs" aria-haspopup="dialog" aria-expanded={open} aria-label={`${seats.length} ${seats.length === 1 ? "seat is" : "seats are"} waiting on you. List them`} onclick={() => (open = !open)}>
    <span class="count" aria-hidden="true">{seats.length}</span>
    <span class="word" aria-hidden="true">waiting</span>
  </button>
{/if}

{#if open && seats.length}
  <div class="scrim" role="presentation" onclick={() => (open = false)} out:fade={{ duration: moveMs(180) }}></div>
  <div class="sheet" bind:this={sheet} out:fly={{ y: "100%", opacity: 1, duration: moveMs(180), easing: cubicIn }} use:backCloses={() => (open = false)} role="dialog" aria-modal="true" aria-labelledby="needs-title" tabindex="-1" onkeydown={(event) => event.key === "Escape" && (open = false)}>
    <h2 id="needs-title" class="th-heading th-heading--sm">Waiting on you</h2>
    <ul>
      {#each seats as seat (seat.sessionId)}
        <li>
          <button type="button" class="row" style:--accent={colorOf(seat)} onclick={() => go(seat)}>
            <Creature role={seat.role} color={colorOf(seat)} size={32} />
            <span class="text"><span class="name">{seat.identity}</span><span class="what">{words(seat)}</span></span>
          </button>
        </li>
      {/each}
    </ul>
    <button type="button" class="button close" onclick={() => (open = false)}>Close</button>
  </div>
{/if}

<style>
  .needs { flex: none; display: inline-flex; align-items: center; gap: 6px; min-height: 40px; padding: 0 12px; border-radius: 999px; border: 1px solid var(--warn); background: var(--warn); color: var(--ground); font: 600 14px/1 var(--font-body); cursor: pointer; }
  .count { min-width: 1ch; text-align: center; }
  /* At 320px the seat's name needs the room, so the pill keeps the count alone. */
  @media (max-width: 360px) { .word { display: none; } .needs { padding: 0 14px; } }
  .scrim { position: fixed; z-index: 70; inset: 0; background: var(--shade); animation: fade-in 200ms var(--ease-arrive); }
  .sheet {
    position: fixed; z-index: 71; left: 0; right: 0; bottom: 0; display: flex; flex-direction: column; gap: 10px; max-height: 80vh;
    padding: 18px calc(var(--safe-right) + var(--gutter)) calc(var(--bottom-clear) + 12px) calc(var(--safe-left) + var(--gutter));
    border-radius: 14px 14px 0 0; border-top: 1px solid var(--line); background: var(--surface); color: var(--text);
    animation: sheet-up 240ms var(--ease-arrive);
  }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; overflow-y: auto; }
  .row { width: 100%; display: flex; align-items: center; gap: 10px; min-height: 52px; padding: 8px 12px; text-align: left; border-radius: 12px; border: 1px solid var(--warn-line); background: var(--warn-fill); color: var(--text); cursor: pointer; }
  .text { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .name { font-weight: 600; font-size: 16px; }
  .what { font-size: 13px; color: var(--warn-text); overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; }
  .close { align-self: stretch; }
</style>
