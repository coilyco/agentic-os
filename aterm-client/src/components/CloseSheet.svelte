<script lang="ts">
  import { backCloses } from "../lib/back.svelte";
  import { moveMs } from "../lib/motion";
  import { cubicIn } from "svelte/easing";
  import { fade, fly } from "svelte/transition";
  import { tick } from "svelte";
  import { app, closeAnyway, closeSeatNow, dismissCloseNote } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";

  // On a phone, Close lives in the seat menu and asks here, a bottom sheet with Keep as the
  // default under the thumb (COI-3913). A refusal from the daemon (COI-3856) says why here too.
  let { session }: { session: Session } = $props();
  const key = $derived(`sheet:${session.id}`);
  let sent = $state(false);
  const open = $derived(app.closing === key || sent);
  let keep = $state<HTMLButtonElement | null>(null);

  $effect(() => {
    if (app.closing === key) void tick().then(() => keep?.focus());
  });

  function hide(): void {
    if (sent) dismissCloseNote();
    sent = false;
    if (app.closing === key) app.closing = null;
  }

  function close(): void {
    sent = true;
    closeSeatNow(session);
  }
</script>

{#if open}
  <div class="scrim" role="presentation" onclick={hide} out:fade={{ duration: moveMs(180) }}></div>
  <div class="sheet" out:fly={{ y: "100%", opacity: 1, duration: moveMs(180), easing: cubicIn }} use:backCloses={hide} role="dialog" aria-modal="true" aria-labelledby="close-sheet-title" tabindex="-1" onkeydown={(event) => event.key === "Escape" && hide()}>
    <h2 id="close-sheet-title">Close {session.identity}?</h2>
    {#if sent && app.closeNote}
      <p class="note" role="alert">{app.closeNote}</p>
      <div class="actions">
        {#if app.closeAction?.kind === "force"}<button type="button" class="danger" onclick={closeAnyway}>Close anyway</button>{/if}
        <button type="button" class="keep" onclick={hide}>{app.closeAction?.kind === "force" ? "Keep" : "Dismiss"}</button>
      </div>
    {:else if sent}
      <p class="note" role="status">Closing {session.identity}.</p>
    {:else}
      <p class="note">The seat ends, and its terminal with it.</p>
      <div class="actions">
        <button type="button" class="danger" onclick={close}>Close</button>
        <button type="button" class="keep" bind:this={keep} onclick={hide}>Keep</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .scrim { position: fixed; z-index: 70; inset: 0; background: var(--shade); }
  .sheet {
    position: fixed; z-index: 71; left: 0; right: 0; bottom: 0; display: flex; flex-direction: column; gap: 10px;
    padding: 18px calc(var(--safe-right) + var(--gutter)) calc(var(--bottom-clear) + 12px) calc(var(--safe-left) + var(--gutter));
    border-radius: 14px 14px 0 0; border-top: 1px solid var(--line); background: var(--surface); color: var(--text);
  }
  h2 { margin: 0; font: 600 18px var(--font-display); overflow-wrap: anywhere; }
  .note { margin: 0; font-size: 14px; color: var(--text-soft); }
  /* Keep sits on the right, under a right thumb, and Close away from it. */
  .actions { display: flex; gap: 10px; margin-top: 6px; }
  button { flex: 1; min-height: 48px; padding: 0 14px; border-radius: 10px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 15px var(--font-body); }
  .keep { background: var(--surface-2, var(--surface)); border-color: var(--brand); }
  .danger { border-color: var(--danger); color: var(--danger-text); }
  button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .scrim { animation: fade-in 200ms var(--ease-arrive); }
  .sheet { animation: sheet-up 240ms var(--ease-arrive); }
</style>
