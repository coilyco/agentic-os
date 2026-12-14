<script lang="ts">
  import { backCloses } from "../lib/back.svelte";
  import { onMount, tick } from "svelte";
  import { app } from "../lib/app.svelte";
  import { kindWords, timeLeft } from "../lib/approvals";
  import { answerApproval, approvals, currentApproval, putOff, refreshApprovals } from "../lib/approvals.svelte";
  import { deviceWords } from "../lib/device-words";

  // A seat asked for a guarded action, and only Kai's key answers it (COI-3960). It comes up
  // full screen and focused, over everything, until it is answered, put off, or expires.
  let now = $state(Date.now());
  const shown = $derived(currentApproval(now));
  const waiting = $derived(approvals.list.filter((each) => each.expires > now && !approvals.later.includes(each.id)).length);
  const settled = $derived(approvals.settled);
  let heading = $state<HTMLHeadingElement>();
  let root = $state<HTMLDivElement>();

  // The daemon pushes the list when it changes. Features arrive with each welcome, and a
  // subscribe replays them, so a fresh connection asks once.
  $effect(() => {
    const connection = app.connection;
    approvals.list = [];
    if (!connection) return;
    return connection.subscribe((event) => {
      if (event.type === "approvals") approvals.list = event.approvals;
      else if (event.type === "features") void refreshApprovals();
    });
  });

  onMount(() => {
    const tickTimer = setInterval(() => (now = Date.now()), 1000);
    const back = () => document.visibilityState === "visible" && void refreshApprovals();
    document.addEventListener("visibilitychange", back);
    return () => {
      clearInterval(tickTimer);
      document.removeEventListener("visibilitychange", back);
    };
  });

  // Focus lands on the heading, not on Approve, so a stray Enter answers nothing.
  let focused = "";
  $effect(() => {
    const id = shown?.id ?? "";
    if (id && id !== focused) {
      focused = id;
      void tick().then(() => heading?.focus());
    }
    if (!id) focused = "";
  });

  // A button pressed on the notification answers once the prompt is up.
  let ran = 0;
  $effect(() => {
    const focus = approvals.focus;
    if (!focus || !focus.choice || focus.n === ran || shown?.id !== focus.id) return;
    ran = focus.n;
    void answerApproval(focus.id, focus.choice === "approve");
  });

  function key(event: KeyboardEvent): void {
    if (event.key === "Escape" && shown && !approvals.busy) {
      event.preventDefault();
      putOff(shown.id);
    } else if (event.key === "Tab" && root) {
      const stops = [...root.querySelectorAll<HTMLElement>("button:not([disabled])")];
      if (stops.length === 0) return;
      const first = stops[0]!;
      const last = stops[stops.length - 1]!;
      if (event.shiftKey && (document.activeElement === first || document.activeElement === heading)) (event.preventDefault(), last.focus());
      else if (!event.shiftKey && document.activeElement === last) (event.preventDefault(), first.focus());
    }
  }
</script>

{#if shown}
  {@const busy = approvals.busy === shown.id}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="approval" use:backCloses={() => !approvals.busy && putOff(shown.id)} role="alertdialog" aria-modal="true" aria-labelledby="approval-title" aria-describedby="approval-what" tabindex="-1" bind:this={root} onkeydown={key}>
    <div class="card">
      <p class="eyebrow">{shown.host}{waiting > 1 ? ` // 1 of ${waiting} waiting` : ""}</p>
      <h1 id="approval-title" tabindex="-1" bind:this={heading}>Approve {kindWords(shown.kind)}?</h1>
      <p id="approval-what" class="what">{shown.what}</p>
      <p class="who">Asked by <strong>{shown.asker}</strong>. <span class="left">{timeLeft(shown.expires, now)}</span></p>
      {#if approvals.error}<p class="error" role="alert">{approvals.error}</p>{/if}
      {#if busy}<p class="status" role="status">{deviceWords().approving}</p>{/if}
      <div class="actions">
        <button type="button" class="button deny" disabled={busy} onclick={() => answerApproval(shown.id, false)}>Deny</button>
        <button type="button" class="button primary" disabled={busy} onclick={() => answerApproval(shown.id, true)}>Approve</button>
      </div>
      <button type="button" class="later" disabled={busy} onclick={() => putOff(shown.id)}>Not now</button>
    </div>
  </div>
{/if}
<!-- Said over the next prompt too, so an answer is confirmed even when another waits. -->
{#if settled}
  <p class="settled" role="status">{settled.approve ? "Approved. The seat can go on." : "Denied. Nothing changed."}</p>
{/if}

<style>
  .approval { position: fixed; inset: 0; z-index: 80; display: grid; place-items: center; padding: calc(var(--top-clear) + 16px) max(16px, var(--safe-right)) calc(var(--bottom-clear) + 16px) max(16px, var(--safe-left)); background: var(--ground); color: var(--text); overflow-y: auto; }
  .approval:focus { outline: none; }
  .card { width: min(100%, 440px); display: flex; flex-direction: column; gap: 12px; }
  .eyebrow { margin: 0; font: 600 13px var(--font-display); letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); overflow-wrap: anywhere; }
  h1 { margin: 0; font: 600 clamp(24px, 7vw, 32px)/1.15 var(--font-display); overflow-wrap: anywhere; }
  h1:focus { outline: none; }
  h1:focus-visible { outline: 2px solid var(--brand); outline-offset: 4px; border-radius: 4px; }
  .what { margin: 0; font-size: 17px; line-height: 1.45; overflow-wrap: anywhere; }
  .who { margin: 0; font-size: 15px; color: var(--text-soft); overflow-wrap: anywhere; }
  .left { color: var(--warn-text); white-space: nowrap; }
  .error { margin: 0; padding: 10px 12px; border-radius: 8px; border: 1px solid var(--danger); color: var(--danger-text); font-size: 15px; overflow-wrap: anywhere; }
  .status { margin: 0; font-size: 15px; color: var(--text-soft); }
  .actions { display: flex; gap: 12px; margin-top: 8px; }
  .actions .button { flex: 1 1 0; min-height: 56px; font-size: 17px; justify-content: center; }
  .deny { border-color: var(--danger); color: var(--danger-text); background: transparent; font-weight: 600; }
  .later { align-self: center; min-height: 44px; padding: 0 16px; border: none; background: none; color: var(--text-soft); font: 600 15px var(--font-body); text-decoration: underline; }
  button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  button:disabled { opacity: 0.6; }
  .settled { position: fixed; z-index: 80; left: 50%; bottom: calc(var(--bottom-clear) + 16px); transform: translateX(-50%); max-width: calc(100vw - 32px); margin: 0; padding: 12px 16px; border-radius: 10px; background: var(--surface); border: 1px solid var(--line); color: var(--text); font-size: 15px; }
  .card { animation: lift-in 220ms var(--ease-arrive); }
</style>
