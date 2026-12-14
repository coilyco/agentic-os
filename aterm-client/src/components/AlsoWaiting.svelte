<script lang="ts">
  import { app, asksOf, goToAsk, openByPerson, waitingSeats } from "../lib/app.svelte";

  /** Who else is waiting, on a question's sheet, which covers the seat banner (COI-4955). */
  let { sessionId }: { sessionId: string } = $props();

  const others = $derived(waitingSeats().filter((seat) => seat.sessionId !== sessionId));
  const words = $derived(others.length === 1 ? `${others[0]!.identity} is waiting too` : `${others.length} more seats are waiting`);

  function next(): void {
    const seat = others[0];
    if (!seat || !app.sessions.some((each) => each.id === seat.sessionId)) return;
    const asked = asksOf(seat.sessionId)[0];
    if (asked) goToAsk(asked);
    else openByPerson(seat.sessionId);
  }
</script>

{#if others.length > 0}<button type="button" onclick={next}>{words}</button>{/if}

<style>
  button { flex: none; align-self: flex-start; min-height: 44px; padding: 0 12px; border-radius: 999px; border: 1px solid var(--warn); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
