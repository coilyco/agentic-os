<script lang="ts">
  import { goToAsk } from "../lib/app.svelte";
  import type { Ask, Session } from "../lib/protocol";

  /** Workers' questions routed through this seat. Each is answered on the seat that asked. */
  let { pointers }: { pointers: { ask: Ask; seat: Session }[] } = $props();
</script>

<div class="relayed">
  {#each pointers as { ask, seat } (ask.id)}
    <div class="pointer">
      <p role="status"><strong>{seat.identity} asks you</strong> <span class="question">{ask.question}</span></p>
      <button type="button" onclick={() => goToAsk(ask)}>Go to {seat.identity}</button>
    </div>
  {/each}
</div>

<style>
  /* Several workers can wait at once, so the list scrolls before it takes the screen. */
  .relayed { flex: none; max-height: 40vh; overflow-y: auto; border-top: 1px solid var(--brand); background: var(--surface); color: var(--text); }
  .pointer { padding: 8px 12px; display: flex; align-items: center; gap: 8px 12px; flex-wrap: wrap; }
  .pointer + .pointer { border-top: 1px solid var(--control-line); }
  p { flex: 1 1 200px; min-width: 0; margin: 0; display: flex; flex-direction: column; font-size: 14px; }
  .question { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: anywhere; color: var(--text-soft); }
  button { min-height: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--brand); background: transparent; color: var(--text); font-weight: 600; overflow-wrap: anywhere; }
  button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
</style>
