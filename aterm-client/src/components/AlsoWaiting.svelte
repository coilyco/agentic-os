<script lang="ts">
  import { app, asksOf, goToAsk, openByPerson, waitingSeats } from "../lib/app.svelte";

  /** The other questions waiting: this seat's own, and on a sheet the other seats' (COI-4955). */
  let { sessionId, sheet }: { sessionId: string; sheet: boolean } = $props();

  const mine = $derived(asksOf(sessionId));
  const at = $derived(Math.max(0, mine.findIndex((ask) => ask.id === app.askShown[sessionId])));
  // A sheet covers the seat banner, so it names who else is waiting.
  const others = $derived(sheet ? waitingSeats().filter((seat) => seat.sessionId !== sessionId) : []);
  const words = $derived(others.length === 1 ? `${others[0]!.identity} is waiting too` : `${others.length} more seats are waiting`);

  function mineNext(): void {
    const next = mine[(at + 1) % mine.length]!;
    app.askOpen[next.id] = true;
    app.askShown[sessionId] = next.id;
  }

  function seatNext(): void {
    const seat = others[0];
    if (!seat || !app.sessions.some((each) => each.id === seat.sessionId)) return;
    const asked = asksOf(seat.sessionId)[0];
    if (asked) goToAsk(asked);
    else openByPerson(seat.sessionId);
  }
</script>

{#if mine.length > 1 || others.length > 0}
  <div class="waiting">
    {#if mine.length > 1}<button type="button" onclick={mineNext}>Next question // {at + 1} of {mine.length}</button>{/if}
    {#if others.length > 0}<button type="button" onclick={seatNext}>{words}</button>{/if}
  </div>
{/if}

<style>
  .waiting { flex: none; display: flex; flex-wrap: wrap; gap: 8px; }
  button { min-height: 44px; padding: 0 12px; border-radius: 999px; border: 1px solid var(--warn); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
